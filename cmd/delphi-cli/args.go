package main

import "strings"

// reorderArgs moves flags (and values for non-boolean flags) ahead of positional arguments
// so Go's flag.FlagSet accepts flags before or after positional parameters while respecting "--".
func reorderArgs(args []string, boolFlags map[string]bool) []string {
	flags := make([]string, 0, len(args))
	positionals := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			out := make([]string, 0, len(args))
			out = append(out, flags...)
			out = append(out, "--")
			out = append(out, positionals...)
			out = append(out, args[i+1:]...)
			return out
		}
		if len(arg) > 1 && arg[0] == '-' {
			name := strings.TrimLeft(arg, "-")
			if strings.Contains(name, "=") {
				flags = append(flags, arg)
				continue
			}
			flags = append(flags, arg)
			if name == "h" || name == "help" || boolFlags[name] {
				continue
			}
			if i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		positionals = append(positionals, arg)
	}

	out := make([]string, 0, len(args))
	out = append(out, flags...)
	out = append(out, positionals...)
	return out
}
