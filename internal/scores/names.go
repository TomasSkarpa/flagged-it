package scores

import (
	"math/rand"
	"strconv"
	"strings"
)

// Nicknames are picked from these lists, never typed. The board is public and
// made for kids: no free text means no real names, no insults, no moderation.
// The words are chosen to read the same in most languages.

var nameWords = []string{
	"Turbo", "Mega", "Super", "Ultra", "Hyper", "Giga", "Ninja", "Disco",
	"Robo", "Astro", "Pixel", "Retro", "Magic", "Nitro", "Happy", "Lucky",
	"Banana", "Karate", "Rocket", "Cosmo", "Jumbo", "Pirate", "Laser", "Comet",
}

type animal struct{ name, emoji string }

var nameAnimals = []animal{
	{"Panda", "🐼"}, {"Koala", "🐨"}, {"Tiger", "🐯"}, {"Lion", "🦁"},
	{"Fox", "🦊"}, {"Zebra", "🦓"}, {"Gorilla", "🦍"}, {"Lama", "🦙"},
	{"Dolphin", "🐬"}, {"Shark", "🦈"}, {"Octopus", "🐙"}, {"Penguin", "🐧"},
	{"Flamingo", "🦩"}, {"Owl", "🦉"}, {"Gecko", "🦎"}, {"Cobra", "🐍"},
	{"Dino", "🦖"}, {"Dragon", "🐲"}, {"Unicorn", "🦄"}, {"Rhino", "🦏"},
	{"Giraffe", "🦒"}, {"Frog", "🐸"}, {"Wolf", "🐺"}, {"Turtle", "🐢"},
}

// Nick is a nickname together with its avatar emoji.
type Nick struct {
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}

func randomNick() Nick {
	a := nameAnimals[rand.Intn(len(nameAnimals))]
	return Nick{Name: nameWords[rand.Intn(len(nameWords))] + " " + a.name, Avatar: a.emoji}
}

// parseNick accepts "<word> <animal>" built from the lists, optionally with a
// number ("Turbo Panda 7"), and returns the canonical nickname.
func parseNick(name string) (Nick, bool) {
	parts := strings.Fields(name)
	if len(parts) != 2 && len(parts) != 3 {
		return Nick{}, false
	}
	var n Nick
	for _, w := range nameWords {
		if w == parts[0] {
			n.Name = w
		}
	}
	if n.Name == "" {
		return Nick{}, false
	}
	for _, a := range nameAnimals {
		if a.name == parts[1] {
			n.Name += " " + a.name
			n.Avatar = a.emoji
		}
	}
	if n.Avatar == "" {
		return Nick{}, false
	}
	if len(parts) == 3 {
		num, err := strconv.Atoi(parts[2])
		if err != nil || num < 2 || num > 99999 || strconv.Itoa(num) != parts[2] {
			return Nick{}, false
		}
		n.Name += " " + parts[2]
	}
	return n, true
}
