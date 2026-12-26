package contract

type VariablesResponse struct {
	// Variables are ordered by name.
	Variables []Variable `json:"variables"`
}

type Variable struct {
	ID string `json:"id"`
	// Name is not that of any other one. If two PCs gave the same without knowing, one shows a number.
	Name               string `json:"name"`
	VariableDefinition `tstype:",extends"`
	// ProductCount is how many products use it, themselves or through other variables.
	ProductCount int64 `json:"productCount"`
	// Revision is what VariableInput asks for.
	Revision string `json:"revision"`
}

// VariableDefinition is what a variable stands for.
type VariableDefinition struct {
	// Formula is as the user writes it, such as "LAPICES + 21%".
	Formula string `json:"formula"`
	// IsTax tells whether it is part of the price but not of what the shop earns.
	IsTax bool `json:"isTax"`
}

// VariableInput is the body that creates a variable, or changes it. What the user left as it was is
// null, so that saving does not undo what another PC did meanwhile. A new one needs both.
type VariableInput struct {
	// Revision is that of the variable when the user began. It is empty for a new one.
	Revision   string              `json:"revision"`
	Name       *string             `json:"name" tstype:"string | null,required"`
	Definition *VariableDefinition `json:"definition" tstype:"VariableDefinition | null,required"`
}

type VariableCreatedResponse struct {
	ID string `json:"id"`
}
