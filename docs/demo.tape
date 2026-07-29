# roamr demo recording. Regenerate with:  vhs docs/demo.tape
# Requires roamr on PATH (brew install --cask sourabh-khot65/tap/roamr).
Output docs/demo.gif
Require roamr

Set Shell bash
Set FontSize 16
Set Width 1024
Set Height 480
Set Padding 24
Set Theme "Catppuccin Mocha"
Set TypingSpeed 55ms

# The reveal: Office-2G has 100% signal but ranks last, and roamr says why
# (2.4 GHz, old WiFi standard). Full bars != actually good.
Sleep 800ms
Type "roamr --demo --why"
Sleep 500ms
Enter
Sleep 6s
