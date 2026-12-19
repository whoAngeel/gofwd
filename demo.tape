# Regenerate the README demo with: vhs demo.tape
Output demo.gif

Require gofwd

Set Shell "bash"
Set Theme "Catppuccin Mocha"
Set FontSize 18
Set LineHeight 1.3
Set Width 1200
Set Height 680
Set Padding 24
Set WindowBar Colorful
Set BorderRadius 10
Set Margin 30
Set MarginFill "#6B50FF"
Set TypingSpeed 60ms

# Clean prompt and no leftover tunnels, off camera.
Hide
Type "export PS1='$ ' CLICOLOR_FORCE=1 && gofwd down --all >/dev/null 2>&1; clear"
Enter
Show

Type "gofwd scan devvm | head -8"
Enter
Sleep 3s

Type "gofwd up devvm 8080=dashboard 5432=db"
Enter
Sleep 5s

Type "gofwd ls"
Enter
Sleep 3s

Type "gofwd down db"
Enter
Sleep 2s

Type "gofwd ls"
Enter
Sleep 3s

# Leave the machine as we found it.
Hide
Type "gofwd down --all >/dev/null 2>&1"
Enter
