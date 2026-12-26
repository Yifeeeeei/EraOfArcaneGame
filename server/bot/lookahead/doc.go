// Package lookahead plays the planned profiles at full strength. For each
// decision it rebuilds the position from what its seat may see, fills the
// hidden zones with cards of decks that fit the public ones, plays every
// promising move several turns on with the fast policies of package bot, and
// changes the policy's own move only for one that did clearly better.
//
// It reads detached observations and public events, like any policy, and gets
// no seat bonuses. Counts, not time, size the work by default, so a decision
// does not depend on the machine or the number of workers.
package lookahead
