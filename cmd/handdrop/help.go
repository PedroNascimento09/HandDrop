package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/PedroNascimento09/handdrop/internal/version"
)

// commands is the one list of subcommands that the help text and every shell
// completion script read, so a new command cannot be missing from one of them.
var commands = []struct{ name, summary string }{
	{"discover", "find HandDrop servers on the network"},
	{"doctor", "print diagnostics for a connection problem"},
	{"status", "show what the running app is doing"},
	{"history", "list what arrived on this PC"},
	{"send", "send files or a text note to the phone (QR in the terminal)"},
	{"receive", "make a receive code and save one phone batch"},
	{"beam", "send files to another HandDrop PC"},
	{"completion", "print a shell completion script (bash, zsh, fish, powershell)"},
	{"version", "print the version"},
	{"help", "show this help"},
}

func versionText() string {
	line := "HandDrop " + version.Version
	if version.IsLocal() {
		line += " (local build)"
	}
	return line
}

func usageText() string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s\n", versionText())
	out.WriteString("Send anything. Keep it local.\n\n")
	out.WriteString("Usage:\n")
	out.WriteString("  handdrop [flags]                 start the app (native window on Windows, server elsewhere)\n")
	for _, command := range commands {
		fmt.Fprintf(&out, "  handdrop %-26s %s\n", command.name+" [flags]", command.summary)
	}
	out.WriteString("\nRun flags (handdrop):\n")
	out.WriteString("  -port N        port to listen on (default 8778)\n")
	out.WriteString("  -lan=false     keep the server on this machine only\n")
	out.WriteString("  -dir PATH      folder for received files\n")
	out.WriteString("  -announce      announce the service with mDNS (default true)\n")
	out.WriteString("  -window=false  print the address and serve without the window\n")
	out.WriteString("  -browser       open the page in the default browser instead of the window\n")
	out.WriteString("\nRun \"handdrop <command> -h\" for the flags of a command.\n")
	out.WriteString("Docs: https://github.com/PedroNascimento09/HandDrop\n")
	return out.String()
}

func commandNames() []string {
	names := make([]string, 0, len(commands))
	for _, command := range commands {
		names = append(names, command.name)
	}
	return names
}

// completionScript returns the completion script for one supported shell.
// It builds every script from the same command list so the help and the
// completions never disagree.
func completionScript(shell string) (string, bool) {
	names := commandNames()
	switch strings.ToLower(strings.TrimSpace(shell)) {
	case "bash":
		return fmt.Sprintf(`# bash completion for HandDrop
_handdrop() {
  local cur="${COMP_WORDS[COMP_CWORD]}"
  if [ "$COMP_CWORD" -eq 1 ]; then
    COMPREPLY=( $(compgen -W "%s" -- "$cur") )
  fi
}
complete -F _handdrop handdrop
`, strings.Join(names, " ")), true
	case "zsh":
		return fmt.Sprintf(`#compdef handdrop
_handdrop() {
  local -a commands
  commands=(%s)
  if (( CURRENT == 2 )); then
    compadd -- $commands
  fi
}
compdef _handdrop handdrop
`, strings.Join(names, " ")), true
	case "fish":
		var out strings.Builder
		out.WriteString("# fish completion for HandDrop\n")
		for _, command := range commands {
			fmt.Fprintf(&out, "complete -c handdrop -n __fish_use_subcommand -a %s -d \"%s\"\n", command.name, command.summary)
		}
		return out.String(), true
	case "powershell":
		quoted := make([]string, 0, len(names))
		for _, name := range names {
			quoted = append(quoted, "'"+name+"'")
		}
		return fmt.Sprintf(`# PowerShell completion for HandDrop
Register-ArgumentCompleter -Native -CommandName handdrop -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $commands = @(%s)
    $commands | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
}
`, strings.Join(quoted, ", ")), true
	}
	return "", false
}

func runCompletion(args []string) {
	if len(args) == 1 {
		if script, ok := completionScript(args[0]); ok {
			fmt.Print(script)
			return
		}
	}
	fmt.Fprintln(os.Stderr, "usage: handdrop completion <bash|zsh|fish|powershell>")
	os.Exit(2)
}
