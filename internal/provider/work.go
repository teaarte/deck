package provider

// Work is who does a part of the work of a project: the kind of work, the model it goes to now, the models assigned
// to it in order, the models of deck that could take it, and the price of the model it goes to.
type Work struct {
	Role    string   `json:"role,omitempty" enum:"agent|text|image|tts|stt|music|video|search|widget"`
	Model   string   `json:"model,omitempty"`
	Models  []string `json:"models,omitempty"`
	Choices []string `json:"choices,omitempty"`
	// ChoiceGroups are the group of each choice, in its order.
	ChoiceGroups []string `json:"choice_groups,omitempty"`
	// ChoiceNotes say each choice in short, such as its price and speed; ChoiceLogos are words naming its model,
	// for its mark; its provider's mark is that of its group.
	ChoiceNotes []string `json:"choice_notes,omitempty"`
	ChoiceLogos []string `json:"choice_logos,omitempty"`
	Price       string   `json:"price,omitempty"`
	// Logo are the words naming the model of Model, for its mark.
	Logo string `json:"logo,omitempty"`
	// Label and Labels say Model and Models by the names of their accounts; ChoiceOptions are Choices with theirs.
	Label         string   `json:"label,omitempty"`
	Labels        []string `json:"labels,omitempty"`
	ChoiceOptions []Option `json:"choice_options,omitempty"`
	// Why is one line of the health of the first model that is down, Down, when the work goes to another.
	Why  string `json:"why,omitempty"`
	Down string `json:"down,omitempty"`
	// LeftOut says why models that have what the work requires are not among its choices.
	LeftOut string `json:"left_out,omitempty"`
}

// Placed is the work of the projects one model stands in: Now what it does now, Fallback where another model does it
// now, after it or while it is down.
type Placed struct {
	Now, Fallback []string
}

// Option is a value the owner picks, with the words the owner reads it by.
type Option struct {
	Value string `json:"value"`
	Label string `json:"label"`
}
