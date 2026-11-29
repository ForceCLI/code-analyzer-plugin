package cpd

// quirks makes the engine reproduce upstream bugs that it does not
// reproduce otherwise (PORT_NOTES.md, "Upstream bugs not reproduced"),
// so that its results can be compared with sf's.  Only builds with the
// cpdquirks build tag set it (quirks_on.go); the engine never sets it.
var quirks = quirksBuild
