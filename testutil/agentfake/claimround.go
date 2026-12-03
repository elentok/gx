package agentfake

// The claims of the claim-cards Design: its claim list, its pass file and the
// scripted findings round all quote these.
const (
	VerifiedClaim      = "The server reads a yes-no gx-question block as one card."
	VerifiedClaimProof = "server/sessions/chat/roundparse"

	WrongClaim      = "The server counts the unchecked claim boxes."
	WrongClaimProof = "server/epics"
	WrongClaimFound = "The server counts only the review findings."
	WrongClaimFix   = "The spec now says the skill's detection reads the claim boxes."

	UnverifiedClaim = "A restarted server keeps an open round."
	// UnverifiedClaimProof is the probe map ticket of the claim that needs a run.
	UnverifiedClaimProof = "demo:claim-epic/01"
)

// claimRound follows gx-design's "Claim cards": one yes/no card per wrong claim,
// with the not verified claims as information inside the first card.
const claimRound = "❓ **Q14** - **Accept the fix for C2?**: A claim was wrong, and the spec is already changed.\n\n" +
	"- Claim: " + WrongClaim + "\n" +
	"- Proof it had: " + WrongClaimProof + "\n" +
	"- The checker found: " + WrongClaimFound + "\n" +
	"- Applied fix: " + WrongClaimFix + "\n\n" +
	"**Not verified** (information, no answer needed)\n\n" +
	"- C3: " + UnverifiedClaim + " Proof: " + UnverifiedClaimProof + "\n\n" +
	"```gx-question\ntype: yes-no\nrecommended: yes\nyes: Checks off C2 with the fix as written.\nno: Say what the spec should say instead.\n```"
