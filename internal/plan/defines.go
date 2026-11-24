package plan

const (
	FILE_NAME  = "plan.md"
	RUNS_DIR   = "runs"
	STATE_ENV  = "XDG_STATE_HOME"
	STATE_DIR  = ".local/state"
	APP_DIR    = "augur"
	DIR_MODE   = 0o700
	FILE_MODE  = 0o600
	HASH_CHARS = 8
	TMP_SUFFIX = ".tmp"

	SECTION_LEARNED  = "Learned"
	SECTION_FINDINGS = "Findings"
	SECTION_QUESTION = "Questions"
	SECTION_ACCESS   = "Access requests"
	SECTION_CHANGES  = "Proposed changes"

	NOTE_LEARNED  = "learned"
	NOTE_QUESTION = "question"
	NOTE_CHANGE   = "change"

	STATUS_SUSPECTED = "suspected"
	STATUS_EVIDENCED = "evidenced"

	SEVERITY_HIGH   = "high"
	SEVERITY_MEDIUM = "medium"
	SEVERITY_LOW    = "low"

	HEADER_PREFIX  = "## "
	NEWLINE        = "\n"
	SPACE          = " "
	INDENT         = "\t"
	FIRST_ID       = 1
	FINDING_ID_RE  = `(?m)^### F(\d+) `
	QUESTION_ID_RE = `(?m)^- Q(\d+):`
	CHANGE_ID_RE   = `(?m)^- \[[ xX]\] P(\d+):`
	REQUEST_ID_RE  = `(?m)^- R(\d+):`
	ALLOWED_TEXT   = "allowed for this run"
	DENIED_TEXT    = "denied"
	EMPTY_TEXT     = "text is empty"
)

func sections() []string {
	return []string{SECTION_LEARNED, SECTION_FINDINGS, SECTION_QUESTION, SECTION_ACCESS, SECTION_CHANGES}
}
