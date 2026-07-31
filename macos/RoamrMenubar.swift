import Cocoa
import ServiceManagement

// roamr menu-bar app. A thin, read-only presentation layer over the roamr CLI:
// it spawns `roamr watch --json` and renders the smoothed, ranked view. It never
// touches your connection — it tells you which saved network is best and nudges
// when something is durably better; you switch from the macOS Wi-Fi menu. (macOS
// gates Wi-Fi switching behind Location permission, which roamr deliberately does
// not ask for.) All scoring/hysteresis lives in the Go engine.

// ── Wire model: mirrors the watch --json contract (schema 1) ──────────────

let expectedSchema = 1

struct WireNetwork: Codable {
    let ssid: String
    let band: String
    let signalPct: Int
    let score: Int
    let smoothed: Double
    let current: Bool
    let reasons: [String]?
    enum CodingKeys: String, CodingKey {
        case ssid, band, score, smoothed, current, reasons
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

// ── Stream: `roamr watch --json` → decoded events ─────────────────────────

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

// ── App: the menu-bar item, rebuilt live each tick ────────────────────────

final class AppDelegate: NSObject, NSApplicationDelegate {
    let statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    var stream: WatchStream?

    // One persistent menu, mutated in place: reassigning statusItem.menu would not
    // refresh a menu that is already open.
    let menu = NSMenu()

    // The stream delivers events on a background queue; we stash the newest under
    // a lock and apply it from uiTimer, which runs in .common mode so updates land
    // even while the menu is open (menu tracking blocks the default run-loop mode).
    let lock = NSLock()
    var pendingEvent: WatchEvent?
    var pendingStop: String?
    var uiTimer: Timer?

    // Staleness: if no tick lands for a while the process may be wedged, so we
    // mute the icon and banner the menu rather than show a silently-old reading.
    var latest: WatchEvent?
    var lastTick: Date?
    var staleShown = false
    let staleAfter: TimeInterval = 25 // ~2.5x the 10s sample interval

    func applicationDidFinishLaunching(_: Notification) {
        menu.autoenablesItems = false
        statusItem.menu = menu
        setIcon(suggested: false, tip: "roamr — starting…")
        infoMenu("Scanning…") // so the icon is clickable before the first tick lands
        startUITimer()
        guard let bin = WatchStream.resolveBinary() else {
            showError("roamr not found. Install: brew install --cask sourabh-khot65/tap/roamr")
            return
        }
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
        lock.unlock()
        if let ev = ev { handle(ev) }
        if let stop = stop { showError("watch stopped: \(stop)") }
        checkStale()
    }

    // Detect a wedged stream (process alive but not ticking) and flag it once.
    func checkStale() {
        guard !staleShown, let last = lastTick, let ev = latest else { return }
        if Date().timeIntervalSince(last) > staleAfter {
            staleShown = true
            setIcon(suggested: false, stale: true, tip: "roamr — no update recently (stream stalled?)")
            rebuildMenu(ev, stale: true)
        }
    }

    func handle(_ ev: WatchEvent) {
        if ev.schema != expectedSchema {
            showError("roamr schema \(ev.schema) unsupported (need \(expectedSchema)); update the app")
            return
        }
        if ev.event == "scan_error" {
            setIcon(suggested: false, tip: "scan error: \(ev.message ?? "unknown")")
            return
        }
        guard ev.event == "tick" else { return }
        latest = ev
        lastTick = Date()
        staleShown = false
        let suggested = ev.suggested ?? false
        let tip = ev.current.map { "On \($0.ssid) — score \(score($0))" } ?? "Not connected"
        setIcon(suggested: suggested, tip: tip)
        rebuildMenu(ev, stale: false)
    }

    // A gauge (quality meter) — distinct from the system WiFi glyph next to it,
    // and on-theme for a tool that scores networks. Orange = something durably
    // better is here; grey = the reading is stale.
    func setIcon(suggested: Bool, stale: Bool = false, tip: String) {
        guard let button = statusItem.button else { return }
        button.image = NSImage(systemSymbolName: "gauge.medium", accessibilityDescription: "roamr")
            ?? NSImage(systemSymbolName: "gauge", accessibilityDescription: "roamr")
        button.image?.isTemplate = true
        button.contentTintColor = stale ? .systemGray : (suggested ? .systemOrange : nil)
        button.toolTip = tip
    }

    func rebuildMenu(_ ev: WatchEvent, stale: Bool) {
        menu.removeAllItems()

        if stale {
            let w = disabled("")
            w.attributedTitle = mono("⚠  data may be stale — stream stalled", color: .systemGray)
            menu.addItem(w)
            menu.addItem(.separator())
        }

        // The two decision points get their "why" inline: why you're on this one,
        // and (if suggested) why the challenger is better.
        if let cur = ev.current {
            menu.addItem(disabled("You're on \(cur.ssid) — score \(score(cur))"))
            addReasons(cur.reasons)
        } else {
            menu.addItem(disabled("Not connected"))
        }

        if ev.suggested == true, let best = ev.best {
            menu.addItem(.separator())
            let item = disabled("")
            item.attributedTitle = mono("→  \(best.ssid) is clearly better — switch from the Wi-Fi menu", color: .systemOrange)
            menu.addItem(item)
            addReasons(best.reasons)
        }

        menu.addItem(.separator())
        for n in ev.networks ?? [] {
            menu.addItem(row(for: n))
        }

        menu.addItem(.separator())
        addFooter()
    }

    // Indented, dimmed "why" lines under a headline network.
    func addReasons(_ reasons: [String]?) {
        for r in reasons ?? [] {
            menu.addItem(disabled("     – \(r)"))
        }
    }

    // One aligned row: marker, SSID, signal bars, score, band. Monospaced so the
    // columns line up; the score is coloured by quality, and each network's "why"
    // hangs off it as a submenu.
    func row(for n: WireNetwork) -> NSMenuItem {
        let marker = n.current ? "●" : " "
        let s = score(n)
        let base = n.current ? NSColor.secondaryLabelColor : NSColor.labelColor
        let line = NSMutableAttributedString()
        line.append(mono("\(marker) \(pad(n.ssid, 18))\(bars(n.signalPct))  ", color: base))
        line.append(mono(lpad(String(s), 3), color: quality(s)))
        line.append(mono("  \(n.band)", color: base))

        let item = NSMenuItem(title: "", action: nil, keyEquivalent: "")
        item.attributedTitle = line
        item.isEnabled = true // enabled so the reasons submenu opens on hover; no action = inert click

        if let reasons = n.reasons, !reasons.isEmpty {
            let sub = NSMenu()
            for r in reasons { sub.addItem(disabled("•  \(r)")) }
            item.submenu = sub
        }
        return item
    }

    // Quality bands for the score colour: good / ok / poor.
    func quality(_ s: Int) -> NSColor {
        switch s {
        case 85...: return .systemGreen
        case 70..<85: return .systemYellow
        default: return .systemRed
        }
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

    @objc func quit() {
        stream?.stop()
        NSApp.terminate(nil)
    }

    // A disabled (non-clickable) item. With menu.autoenablesItems = false these
    // render at full colour but do nothing on click — the menu is informational.
    func disabled(_ title: String) -> NSMenuItem {
        let item = NSMenuItem(title: title, action: nil, keyEquivalent: "")
        item.isEnabled = false
        return item
    }

    // A minimal menu: one disabled status line plus Quit. Used before the first
    // tick ("Scanning…") and for errors, so the icon is always clickable.
    func infoMenu(_ text: String) {
        menu.removeAllItems()
        menu.addItem(disabled(text))
        menu.addItem(.separator())
        addFooter()
    }

    // Footer: the launch-at-login toggle (checkmark reflects the current state)
    // plus Quit.
    func addFooter() {
        let login = NSMenuItem(title: "Open at login", action: #selector(toggleLogin), keyEquivalent: "")
        login.target = self
        login.state = (SMAppService.mainApp.status == .enabled) ? .on : .off
        menu.addItem(login)

        let quit = NSMenuItem(title: "Quit roamr", action: #selector(quit), keyEquivalent: "q")
        quit.target = self
        menu.addItem(quit)
    }

    @objc func toggleLogin() {
        do {
            if SMAppService.mainApp.status == .enabled {
                try SMAppService.mainApp.unregister()
            } else {
                try SMAppService.mainApp.register()
            }
        } catch {
            statusItem.button?.toolTip = "Open at login failed: \(error.localizedDescription)"
        }
    }

    func showError(_ msg: String) {
        setIcon(suggested: false, tip: msg)
        infoMenu(msg)
    }
}

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.accessory) // menu-bar only, no Dock icon
app.run()
