# P4 mobile visual verification (guide §10)

**Status: BLOCKED — no Android emulator.** The host has `adb` but no Android
SDK/emulator (`ANDROID_HOME` unset, `~/Library/Android/sdk` absent), so the
390 px Android screenshots (Login, Today, Record idle/recording, Review,
Dues, More dialog, toast, Review at 200 % font scale) and the §10.5
host-mic E2E could not be taken. No screenshots are faked or substituted.

Verified instead: `docker build --target web -t galla-mobile-web ./mobile`
(`npx expo export -p web`) succeeds, and the full Docker gate passes
(254 tests, `src/lib` coverage 90.63 %). Visual-difference list against the
`docs/ui-revamp/after/*-390.png` twins is in `qa/p4/report.md` §B4; it can
only be completed once an emulator exists.
