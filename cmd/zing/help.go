package main

import (
	"fmt"
	"io"
	"slices"
	"text/tabwriter"
)

type command struct {
	name string
	use  string
	text string
}

var commands = []command{
	{"", "zing", "Open the view, or print the list in a pipe."},
	{"--json", "zing --json [--all] [--owner]", "Print the urgent items and the items for you as JSON. Add --all for all items, and --owner for the full text. Do not give this text to an agent."},
	{"add", "zing add [tool]...", "Connect one more tool, or change one."},
	{"app", "zing app [--yes]", "Open the desktop app. zing asks to install it when it is not there. Add --yes to skip the question."},
	{"auth", "zing auth <source>", "Log in again to gmail, outlook or telegram."},
	{"count", "zing count", "Print the number of items in each lane."},
	{"digest", "zing digest", "Print the urgent items and the items for you as text."},
	{"doctor", "zing doctor", "Check the settings, the sources and zingd."},
	{"done", "zing done <item>", "Remove an item from the list."},
	{"explain", "zing explain <item>", "Show the rule that gives the priority."},
	{"help", "zing help [command]", "Show the commands, or one command."},
	{"init", "zing init", "The first setup: connect your tools, start Zingatia in the background and show the list."},
	{"mcp", "zing mcp", "Give your items to an agent."},
	{"open", "zing open <item>", "Open an item in your browser."},
	{"plan", "zing plan", "Print your plan of the next 7 days."},
	{"remind", "zing remind [<text> <day>]", "Save a reminder, for example: zing remind \"Check the tax ID\" tomorrow. Without words, list the next ones."},
	{"seen", "zing seen", "Mark all new items as seen."},
	{"service", "zing service install|status|uninstall [--yes]", "Keep Zingatia in the background. Add --yes to skip the question."},
	{"snooze", "zing snooze <item> <time>", "Hide an item until a later time."},
	{"sync", "zing sync", "Poll the sources one time."},
	{"telegram", "zing telegram chats [name]", "List your Telegram chats."},
	{"ui", "zing ui", "Open the view."},
	{"undo", "zing undo", "Reverse the last done, snooze or remind."},
	{"update", "zing update [--yes]", "Install the newest version. Add --yes to skip the question."},
	{"version", "zing version", "Show the version."},
	{"watch", "zing watch", "Send the notifications."},
}

// helpTopic tells if the user asks for help, and about which command. The flag counts only in the first two places,
// so the text of a reminder can hold it.
func helpTopic(args []string) (topic string, ok bool) {
	isFlag := func(i int) bool { return i < len(args) && (args[i] == "--help" || args[i] == "-h") }
	switch {
	case isFlag(0):
		return "", true
	case len(args) > 0 && args[0] == "help":
		if len(args) > 1 && !isFlag(1) {
			return args[1], true
		}
		return "", true
	case isFlag(1):
		return args[0], true
	}
	return "", false
}

func printHelp(topic string, out io.Writer) error {
	if topic != "" {
		i := slices.IndexFunc(commands, func(c command) bool { return c.name == topic })
		if i < 0 {
			return unknownCommand(topic)
		}
		_, err := fmt.Fprintf(out, "Usage: %s\n\n%s\n", commands[i].use, commands[i].text)
		return err
	}
	fmt.Fprint(out, "Zingatia shows what needs you.\n\n")
	w := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	for _, c := range commands {
		fmt.Fprintf(w, "%s\t%s\n", c.use, c.text)
	}
	if err := w.Flush(); err != nil {
		return err
	}
	_, err := fmt.Fprint(out, "\nFor one command, run zing <command> --help. Start with zing init.\n")
	return err
}

func unknownCommand(name string) error {
	return fmt.Errorf("zing does not know the command %q. Run zing --help to see the commands.", name)
}
