import Cocoa
import CoreLocation
import CoreWLAN

// roamr menu-bar app. A thin presentation layer over the roamr CLI: it spawns
// `roamr watch --json` and renders the stream. All scoring, smoothing and
// switch logic stay in the Go binary (see internal/render/watchjson.go). Click
// the icon for the ranked list; the icon flips to an alert glyph when a network
// is durably better than the one you're on.

// ── Wire model: mirrors the watch --json contract (schema 1) ──────────────

let expectedSchema = 1

struct WireNetwork: Codable {
    let ssid: String
    let band: String
    let signalPct: Int
    let score: Int
    let smoothed: Double
    let current: Bool
    enum CodingKeys: String, CodingKey {
        case ssid, band, score, smoothed, current
        case signalPct = "signal_pct"
    }
}

struct WatchEvent: Codable {
    let schema: Int
    let event: String
    let seq: Int
    let current: WireNetwork?
    let best: WireNetwork?
    let networks: [WireNetwork]?
    let suggested: Bool?
    let message: String?
}

// ── Stream: `roamr watch --json` → decoded events on the main queue ───────

final class WatchStream {
    private var process: Process?
    private var buffer = Data()
    private var stderr = ""
    private let onEvent: (WatchEvent) -> Void
    private let onStop: (String) -> Void

    init(onEvent: @escaping (WatchEvent) -> Void, onStop: @escaping (String) -> Void) {
        self.onEvent = onEvent
        self.onStop = onStop
    }

    // Common Homebrew paths first, then `which` on the login shell PATH.
    static func resolveBinary() -> String? {
        for p in ["/opt/homebrew/bin/roamr", "/usr/local/bin/roamr"] {
            if FileManager.default.isExecutableFile(atPath: p) { return p }
        }
        let which = Process()
        which.executableURL = URL(fileURLWithPath: "/bin/zsh")
        which.arguments = ["-lc", "command -v roamr"]
        let out = Pipe()
        which.standardOutput = out
        try? which.run()
        which.waitUntilExit()
        let data = out.fileHandleForReading.readDataToEndOfFile()
        let path = String(decoding: data, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
        return path.isEmpty ? nil : path
    }

    func start(binary: String, interval: String = "10s") {
        let p = Process()
        p.executableURL = URL(fileURLWithPath: binary)
        p.arguments = ["watch", "--json", "--interval", interval]
        let pipe = Pipe()
        p.standardOutput = pipe
        pipe.fileHandleForReading.readabilityHandler = { [weak self] handle in
            let chunk = handle.availableData
            if !chunk.isEmpty { self?.consume(chunk) }
        }
        // Capture stderr so a stopped stream reports *why* (e.g. an old roamr
        // that doesn't know --json) instead of a blank "stopped".
        let errPipe = Pipe()
        p.standardError = errPipe
        errPipe.fileHandleForReading.readabilityHandler = { [weak self] handle in
            let s = String(decoding: handle.availableData, as: UTF8.self)
            if !s.isEmpty { self?.stderr += s }
        }
        p.terminationHandler = { [weak self] proc in
            let reason = (self?.stderr.split(separator: "\n").last).map(String.init)
                ?? "roamr exited (code \(proc.terminationStatus))"
            self?.onStop(reason)
        }
        process = p
        try? p.run()
    }

    func stop() {
        process?.terminationHandler = nil
        process?.terminate()
        process = nil
    }

    // Re-buffer stdout into whole NDJSON lines; a read may split or join them.
    // onEvent/onStop fire on the background read queue — the AppDelegate marshals
    // to the UI in a run-loop mode that survives menu tracking.
    private func consume(_ chunk: Data) {
        buffer.append(chunk)
        let newline = UInt8(ascii: "\n")
        while let idx = buffer.firstIndex(of: newline) {
            let line = buffer.subdata(in: buffer.startIndex..<idx)
            buffer.removeSubrange(buffer.startIndex...idx)
            guard !line.isEmpty, let ev = try? JSONDecoder().decode(WatchEvent.self, from: line) else { continue }
            onEvent(ev)
        }
    }
}

// ── App: the menu-bar item, rebuilt each tick ─────────────────────────────

final class AppDelegate: NSObject, NSApplicationDelegate, CLLocationManagerDelegate {
    let statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    var stream: WatchStream?
    var binary: String?

    // CoreWLAN can only read network names (needed to switch) when the app has
    // Location permission, so we request it on launch.
    let locationManager = CLLocationManager()

    // One persistent menu, mutated in place: reassigning statusItem.menu would not
    // refresh a menu that is already open.
    let menu = NSMenu()

    // The stream delivers events on a background queue; we stash the newest under
    // a lock and apply it from uiTimer, which runs in .common mode so updates land
    // even while the menu is open (menu tracking blocks the default run-loop mode).
    let lock = NSLock()
    var pendingEvent: WatchEvent?
    var pendingStop: String?
    var pendingConnectError: String?
    var uiTimer: Timer?

    // While connecting, the icon spins until a watch tick reports we've landed on
    // the target SSID (or the timeout fires). connecting holds that target.
    var connecting: String?
    var spinnerTimer: Timer?
    var timeoutTimer: Timer?
    var spinnerIndex = 0
    let spinnerFrames = ["⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"]

    func applicationDidFinishLaunching(_: Notification) {
        locationManager.delegate = self
        locationManager.requestWhenInUseAuthorization()
        menu.autoenablesItems = false
        statusItem.menu = menu
        setIcon(suggested: false, tip: "roamr — starting…")
        infoMenu("Scanning…") // so the icon is clickable before the first tick lands
        startUITimer()
        guard let bin = WatchStream.resolveBinary() else {
            showError("roamr not found. Install: brew install --cask sourabh-khot65/tap/roamr")
            return
        }
        binary = bin
        stream = WatchStream(
            onEvent: { [weak self] ev in self?.stash { $0.pendingEvent = ev } },
            onStop: { [weak self] reason in self?.stash { $0.pendingStop = reason } }
        )
        stream?.start(binary: bin)
    }

    // Store the newest event/stop under the lock; uiTimer applies it on the main
    // thread. Only the latest tick matters, so an older pending one is superseded.
    func stash(_ mutate: (AppDelegate) -> Void) {
        lock.lock(); mutate(self); lock.unlock()
    }

    func startUITimer() {
        let t = Timer(timeInterval: 0.2, repeats: true) { [weak self] _ in self?.drainPending() }
        RunLoop.main.add(t, forMode: .common)
        uiTimer = t
    }

    func drainPending() {
        lock.lock()
        let ev = pendingEvent; pendingEvent = nil
        let stop = pendingStop; pendingStop = nil
        let connErr = pendingConnectError; pendingConnectError = nil
        lock.unlock()
        if let connErr = connErr { finishConnecting(success: false, reason: connErr) }
        if let ev = ev { handle(ev) }
        if let stop = stop { showError("watch stopped: \(stop)") }
    }

    func handle(_ ev: WatchEvent) {
        if ev.schema != expectedSchema {
            showError("roamr schema \(ev.schema) unsupported (need \(expectedSchema)); update the app")
            return
        }
        if ev.event == "scan_error" {
            if connecting == nil { setIcon(suggested: false, tip: "scan error: \(ev.message ?? "unknown")") }
            return
        }
        guard ev.event == "tick" else { return }

        // Mid-switch: the spinner owns the icon until we land on the target.
        if let target = connecting {
            if ev.current?.ssid == target { finishConnecting(success: true) }
            return
        }

        let suggested = ev.suggested ?? false
        let tip = ev.current.map { "On \($0.ssid) — score \(score($0))" } ?? "Not connected"
        setIcon(suggested: suggested, tip: tip)
        rebuildMenu(ev)
    }

    // A gauge (quality meter) — distinct from the system WiFi glyph next to it,
    // and on-theme for a tool that scores networks. Orange tint is the only
    // state that matters: something durably better is here.
    func setIcon(suggested: Bool, tip: String) {
        guard let button = statusItem.button else { return }
        button.image = NSImage(systemSymbolName: "gauge.medium", accessibilityDescription: "roamr")
            ?? NSImage(systemSymbolName: "gauge", accessibilityDescription: "roamr")
        button.image?.isTemplate = true
        button.contentTintColor = suggested ? .systemOrange : nil
        button.toolTip = tip
    }

    func rebuildMenu(_ ev: WatchEvent) {
        menu.removeAllItems()

        if let cur = ev.current {
            menu.addItem(disabled("You're on \(cur.ssid) — score \(score(cur))"))
        } else {
            menu.addItem(disabled("Not connected"))
        }

        if ev.suggested == true, let best = ev.best {
            let item = NSMenuItem(title: "", action: #selector(connect(_:)), keyEquivalent: "")
            item.attributedTitle = mono("→  Switch to \(best.ssid) — clearly better", color: .systemOrange)
            item.target = self
            item.representedObject = best.ssid
            menu.addItem(item)
        }

        menu.addItem(.separator())
        for n in ev.networks ?? [] {
            menu.addItem(row(for: n))
        }

        menu.addItem(.separator())
        addQuit()
    }

    // One aligned row: marker, SSID, signal bars, score, band. Monospaced so the
    // columns line up regardless of SSID length.
    func row(for n: WireNetwork) -> NSMenuItem {
        let marker = n.current ? "●" : " "
        let title = "\(marker) \(pad(n.ssid, 18))\(bars(n.signalPct))  \(lpad(String(score(n)), 3))  \(n.band)"
        let item = NSMenuItem(title: "", action: #selector(connect(_:)), keyEquivalent: "")
        item.attributedTitle = mono(title, color: n.current ? .secondaryLabelColor : .labelColor)
        item.target = self
        item.representedObject = n.ssid
        return item
    }

    func mono(_ s: String, color: NSColor) -> NSAttributedString {
        NSAttributedString(string: s, attributes: [
            .font: NSFont.monospacedSystemFont(ofSize: 13, weight: .regular),
            .foregroundColor: color,
        ])
    }

    // smoothed is the value roamr ranks on, so showing it keeps the numbers in
    // step with the row order.
    func score(_ n: WireNetwork) -> Int { Int(n.smoothed.rounded()) }

    func bars(_ pct: Int) -> String {
        let n = 5
        let filled = max(0, min(n, Int((Double(pct) * Double(n) / 100.0).rounded())))
        return String(repeating: "▀", count: filled) + String(repeating: "▁", count: n - filled)
    }

    func pad(_ s: String, _ w: Int) -> String {
        let t = s.count > w ? String(s.prefix(w - 1)) + "…" : s
        return t.padding(toLength: w, withPad: " ", startingAt: 0)
    }

    func lpad(_ s: String, _ w: Int) -> String {
        s.count >= w ? s : String(repeating: " ", count: w - s.count) + s
    }

    // Switching is user-initiated (an explicit click), so it doesn't break
    // roamr's passive default. Shells out to the same CLI, then spins until a
    // watch tick confirms we're on the target (or the timeout gives up).
    @objc func connect(_ sender: NSMenuItem) {
        guard let ssid = sender.representedObject as? String else { return }
        connecting = ssid
        startSpinner(ssid)
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            if let err = self?.join(ssid) {
                self?.stash { $0.pendingConnectError = err }
            }
            // success: a watch tick confirms we've landed and stops the spinner.
        }
        timeoutTimer?.invalidate()
        timeoutTimer = Timer.scheduledTimer(withTimeInterval: 20, repeats: false) { [weak self] _ in
            self?.finishConnecting(success: false, reason: "no confirmation after 20s — still on the old network?")
        }
    }

    // Join via CoreWLAN so the join happens in-process using the Keychain
    // credential — nothing on the command line. Returns an error message, or nil
    // on success. `networksetup` can't do this on modern macOS (it won't apply
    // the stored password), which is why roamr's CLI connect fails with -3900.
    func join(_ ssid: String) -> String? {
        guard let iface = CWWiFiClient.shared().interface() else { return "no Wi-Fi interface" }
        do {
            // A named scan yields a CWNetwork to associate to (needs Location).
            let found = try iface.scanForNetworks(withName: ssid)
            guard let net = found.first(where: { $0.ssid == ssid }) ?? found.first else {
                return "network \(ssid) not found in scan (Location permission granted?)"
            }
            // nil password → CoreWLAN uses the stored Keychain credential.
            try iface.associate(to: net, password: nil)
            return nil
        } catch {
            return error.localizedDescription
        }
    }

    // CLLocationManagerDelegate — required for the authorization request to be
    // delivered; no action needed on change.
    func locationManagerDidChangeAuthorization(_: CLLocationManager) {}

    func startSpinner(_ ssid: String) {
        spinnerIndex = 0
        statusItem.button?.image = nil
        statusItem.button?.contentTintColor = nil
        statusItem.button?.title = spinnerFrames[0] // paint the first frame now, no dead beat
        statusItem.button?.toolTip = "Switching to \(ssid)…"
        spinnerTimer?.invalidate()
        let t = Timer(timeInterval: 0.08, repeats: true) { [weak self] _ in
            guard let self = self, let button = self.statusItem.button else { return }
            self.spinnerIndex = (self.spinnerIndex + 1) % self.spinnerFrames.count
            button.title = self.spinnerFrames[self.spinnerIndex]
        }
        // .common so it keeps animating during menu/event tracking, not just idle.
        RunLoop.main.add(t, forMode: .common)
        spinnerTimer = t
    }

    func finishConnecting(success: Bool, reason: String? = nil) {
        guard connecting != nil else { return }
        connecting = nil
        spinnerTimer?.invalidate(); spinnerTimer = nil
        timeoutTimer?.invalidate(); timeoutTimer = nil
        statusItem.button?.title = ""
        if success {
            // The next tick restores the gauge and the menu (● on the new network).
            setIcon(suggested: false, tip: "Switched")
        } else {
            statusItem.button?.image = NSImage(systemSymbolName: "xmark.circle", accessibilityDescription: "failed")
            statusItem.button?.image?.isTemplate = true
            statusItem.button?.contentTintColor = nil
            statusItem.button?.toolTip = "Couldn't switch: \(reason ?? "unknown")"
        }
    }

    @objc func quit() {
        stream?.stop()
        NSApp.terminate(nil)
    }

    func disabled(_ title: String) -> NSMenuItem {
        let item = NSMenuItem(title: title, action: nil, keyEquivalent: "")
        item.isEnabled = false
        return item
    }

    func showError(_ msg: String) {
        setIcon(suggested: false, tip: msg)
        infoMenu(msg)
    }

    // A minimal menu: one disabled status line plus Quit. Used before the first
    // tick ("Scanning…") and for errors, so the icon is always clickable.
    func infoMenu(_ text: String) {
        menu.removeAllItems()
        menu.addItem(disabled(text))
        addQuit()
    }

    func addQuit() {
        let quit = NSMenuItem(title: "Quit roamr", action: #selector(quit), keyEquivalent: "q")
        quit.target = self
        menu.addItem(quit)
    }
}

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.accessory) // menu-bar only, no Dock icon
app.run()
