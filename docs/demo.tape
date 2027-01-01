# VHS script for the README hero GIF.
#
# Install once:  brew install vhs
# Render:        make build && vhs docs/demo.tape   ->   assets/demo.gif
#
# One beat: open cruft, skip one item, ask what it is, clean the rest.
#
# It records in a throwaway home folder filled with empty files that only
# claim a size, so no real paths show up and the numbers stay the same on
# every machine. The short PATH hides brew and docker, which would look at
# the real system. ($HOME, not ~: macOS bash expands the first ~ to the real
# home.) --dry-run on top, so nothing is ever deleted.

Output assets/demo.gif

Set Theme "Catppuccin Mocha"
Set FontSize 20
Set Width 1180
Set Height 560
Set TypingSpeed 60ms
Set PlaybackSpeed 1.0
Set Padding 28
Set Margin 12
Set MarginFill "#1a1a1a"
Set Framerate 30

Hide
Type "export PATH=$PWD/bin:/usr/bin:/bin:/usr/sbin:/sbin HOME=$(cd $(mktemp -d) && pwd -P)"
Enter
Type "fake() { mkdir -p $HOME/$2 && truncate -s $1 $HOME/$2/data; }"
Enter
Type "fake 612m Library/Caches/pip; fake 1900m .gradle/caches"
Enter
Type "fake 3900m Library/Developer/Xcode/DerivedData; fake 24g .ollama/models"
Enter
Type "fake 1200m code/old-app/node_modules; touch -t 202601010000 ~/code/old-app/package.json"
Enter
Type `export PS1='\[\e[1;32m\]❯\[\e[0m\] '`
Enter
Type "cd; clear"
Enter
Sleep 500ms
Show

Type "cruft --dry-run"
Sleep 400ms
Enter
Sleep 3000ms

# Leave one out.
Down
Sleep 500ms
Space
Sleep 1000ms

# What is this?
Type "?"
Sleep 3000ms
Escape
Sleep 800ms

Enter
Sleep 1800ms
Type "y"
Sleep 3500ms
