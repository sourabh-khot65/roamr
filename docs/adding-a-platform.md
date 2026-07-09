# Adding a platform (or a new data source)

roamr's whole point is that supporting a new OS is *additive*. Here is the full
checklist — you should not need to touch the engine, scorer, CLI or renderers.

## Add a new OS (e.g. FreeBSD)

1. Create `pkg/provider/freebsd/freebsd.go` with a `Provider` type that
   implements all five `NetworkProvider` methods. Return real data where you can
   and `provider.ErrUnsupported` where you cannot.
2. Fill in `Capabilities()` honestly — set only the flags your data source can
   actually back (`Scan`, `KnownNetworks`, `CurrentLink`, `Connect`,
   `ChannelUtil`, `PHYMode`, `NeedsPermission`).
3. Add a build-tagged constructor `pkg/provider/provider_freebsd.go`:
   ```go
   //go:build freebsd
   package provider
   import "github.com/sourabh-khot65/roamr/pkg/provider/freebsd"
   func Default() NetworkProvider { return freebsd.New() }
   ```
   and update the `!`-list in `provider_other.go` so the fallback excludes it.
4. Put sample command output in `testdata/` and write a parser test against it —
   no hardware required.

That is the entire surface area. The scorer and CLI pick up the new platform for
free.

## Add a new scoring signal (e.g. BSSID load via 802.11k)

1. Add the field to `model.Network` and (if optional) a flag to
   `model.Capabilities`.
2. Add a weight and a scoring branch (with a `Reason`) in `pkg/score/score.go`.
3. Populate the field in whichever providers can supply it; others leave it zero
   and the scorer skips it via the capability flag.
4. Add a case to `pkg/score/score_test.go`.

## Golden rules

- **Scan must stay passive** — never change the active connection.
- **Never invent data.** If you cannot measure a signal, leave it zero and
  report it absent in `Capabilities`.
- **Parse against fixtures.** OS command output is locale/version sensitive; pin
  examples in `testdata/`.
