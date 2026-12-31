// Package fairshare verifies a three-donor allocation across three public
// projects. Authentication, custody and deadlines belong to the calling app.
//
//tealgo:package
package fairshare

// Three amounts of up to this keep every product below 2^64.
const most uint64 = 10_000

// Verify reads fifteen big-endian uint64s: contributions, spends, then
// three rows of values. Malformed plans abort. A failed score returns false.
func Verify(plan bytes) bool {
	Assert(len(plan) == 120, "plan size")
	a := ExtractUint64(plan, 0)
	b := ExtractUint64(plan, 8)
	c := ExtractUint64(plan, 16)
	Assert(a > 0 && b > 0 && c > 0 && a <= most && b <= most && c <= most, "contributions")
	budget := a + b + c
	x := ExtractUint64(plan, 24)
	y := ExtractUint64(plan, 32)
	z := ExtractUint64(plan, 40)
	Assert(budget <= most && x <= budget && y <= budget && z <= budget && x+y+z == budget, "spending")
	ax := ExtractUint64(plan, 48)
	ay := ExtractUint64(plan, 56)
	az := ExtractUint64(plan, 64)
	bx := ExtractUint64(plan, 72)
	by := ExtractUint64(plan, 80)
	bz := ExtractUint64(plan, 88)
	cx := ExtractUint64(plan, 96)
	cy := ExtractUint64(plan, 104)
	cz := ExtractUint64(plan, 112)
	Assert(ax <= 10 && ay <= 10 && az <= 10 && bx <= 10 && by <= 10 && bz <= 10 && cx <= 10 && cy <= 10 && cz <= 10, "values")
	u := ax*x + ay*y + az*z
	v := bx*x + by*y + bz*z
	w := cx*x + cy*y + cz*z
	Assert(u > 0 && v > 0 && w > 0, "zero utility")
	// Each side is bounded by (10 * budget)^3. Include unfunded projects.
	limit := u * v * w
	first := a * v * w
	second := b * u * w
	third := c * u * v
	return first*ax+second*bx+third*cx <= limit &&
		first*ay+second*by+third*cy <= limit &&
		first*az+second*bz+third*cz <= limit
}

// Snapshot binds fixed-width fields to this application on this network.
// Check identities and Verify the plan before accepting the commitment.
func Snapshot(donors, projects, plan bytes, cutoff, deadline uint64) bytes {
	Assert(len(donors) == 96 && len(projects) == 96 && len(plan) == 120, "field length")
	// Keep ten complete rounds for settlement after the final pledge.
	Assert(cutoff > 0 && deadline > cutoff && deadline-cutoff >= 10, "settlement window")
	return Hash(sha256, "TealGo/CL15/windows"+global.GenesisHash+Itob(app.ID)+Itob(cutoff)+Itob(deadline)+donors+projects+plan)
}
