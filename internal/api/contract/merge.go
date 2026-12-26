package contract

// MergeResponse is how the data of this PC and those of the one that is being linked would be together. Nothing changes
// in any of the two until the user says that they want to go on.
type MergeResponse struct {
	DeviceID   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
	// Variables have to be settled first, with the same requests as those of the review but under /api/network/merge,
	// because the prices depend on them.
	Variables []VariableConflict `json:"variables"`
	// OnlyHere and OnlyThere are how many products are in one of the PCs.
	OnlyHere  int `json:"onlyHere"`
	OnlyThere int `json:"onlyThere"`
	// Same are how many are in both with the same name, barcode and price, and Different those that have another one.
	Same      int `json:"same"`
	Different int `json:"different"`
	// Doubtful are how many have the same barcode, which is not one of a manufacturer, and another name. They are always
	// left to be reviewed.
	Doubtful int `json:"doubtful"`
	// HasUnitsInBoth tells whether there are units of the same product in both PCs, so that Units has to be answered.
	HasUnitsInBoth bool `json:"hasUnitsInBoth"`
}

// MergeInput is what the user decides about all the products that are in both PCs.
type MergeInput struct {
	// Units is which PC knows how many there are. With MergeAnswerNeither those of both are added.
	Units MergeAnswer `json:"units"`
	// Details is which PC is right about what is different. With MergeAnswerNeither it is left to be reviewed.
	Details MergeAnswer `json:"details"`
}

type MergeAnswer string

const (
	MergeAnswerHere    MergeAnswer = "here"
	MergeAnswerThere   MergeAnswer = "there"
	MergeAnswerNeither MergeAnswer = "neither"
)

// MergeResult is that of two PCs that were linked.
type MergeResult struct {
	// ToReview is how many things somebody has to decide.
	ToReview int `json:"toReview"`
}
