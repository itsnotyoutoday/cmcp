// Package audio holds the decision logic of CMCP sound (spec 9) and no rendering: sound
// resolution order (local era file, pack sample, recipe, bell, silence), era selection,
// recipe value mapping and the deterministic variation generator (mulberry32).
// Playing is the client's job (Web Audio in SquatClient; gtf has only the optional bell).
package audio
