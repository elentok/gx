package spec

// JudgeSeed is the record of one seeded Judge: the judge ticket and the
// follow-up it judges, both addresses (project:epic/id).
type JudgeSeed struct{ Judge, FollowUp string }
