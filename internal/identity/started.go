package identity

// StartedAs returns the first words of the command line of the nearest process
// above this one that runs the program with this name, as far as the system
// tells them: a few at most, and none on Windows. They answer one question and
// are never stored, because a command line can hold what the user typed.
func StartedAs(program string) []string {
	for _, p := range Self().Parents {
		if p.Exe != "" && baseName(p.Exe) == program || p.Exe == "" && p.Name == program {
			_, words, _ := hints(p.PID, "") // without a file name it reads the command line
			return words
		}
	}
	return nil
}
