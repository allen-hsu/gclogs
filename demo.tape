# vhs script for the README demo. Generate with:  vhs demo.tape
# (requires a local ./gclogs binary: `go build -o gclogs .`)

Output demo.gif

Set Theme "Catppuccin Mocha"
Set FontSize 13
Set Width 1180
Set Height 680
Set Padding 14
Set TypingSpeed 60ms

Hide
Type "./gclogs --demo"
Enter
Sleep 2.5s
Show

Sleep 1s

# Browse resources — logs load automatically as the cursor moves
Down
Sleep 800ms
Down
Sleep 800ms
Down
Sleep 1.2s

# Into the log pane and scroll a little
Right
Sleep 500ms
Down
Down
Down
Sleep 1s
Left
Sleep 600ms

# Instant search with subtle highlight
Type "/"
Sleep 400ms
Type "error"
Sleep 1.6s
Escape
Sleep 700ms

# One-key "errors only"
Type "e"
Sleep 1.8s
Type "e"
Sleep 800ms

# Time-range menu
Type "t"
Sleep 1.4s
Escape
Sleep 600ms

# Live tail — watch the pulsing indicator and new lines stream in
Type "f"
Sleep 4.5s
Type "f"
Sleep 800ms

# Switch to GCE instances
Type "2"
Sleep 1.2s
Down
Sleep 1.4s

Type "q"
Sleep 1s
