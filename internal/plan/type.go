package plan

// Plan is the plan.md file of one repo: the single record of what Augur
// learned, found, asked and proposed.
type Plan struct {
	path string
}

// Evidence is one quoted span of code. Line is where the quote starts.
type Evidence struct {
	File  string `json:"file"`
	Line  int    `json:"line"`
	Quote string `json:"quote"`
}

// Finding is a claim about the code with its proof.
type Finding struct {
	Title     string     `json:"title"`
	Severity  string     `json:"severity"`
	Claim     string     `json:"claim"`
	Evidence  []Evidence `json:"evidence"`
	Reasoning string     `json:"reasoning"`
	Test      string     `json:"test"`
}

// AccessRequest records a request_access call and its outcome.
type AccessRequest struct {
	Kind    string
	Target  string
	Reason  string
	Allowed bool
	Nix     string
	When    string
}
