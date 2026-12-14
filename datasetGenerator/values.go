package datasetGenerator

import (
	"fmt"
	"github.com/relspeek-com/granitedb/query"
	"math/rand"
)

var firstNames = []string{
	"alan",
	"edsger", "dennis", "bjarne", "james", "barbara",
	"charles", "stephen", "andrew", "ken", "brian",
	"larry", "sergey", "marvin", "john", "richard",
	"butler", "fernando", "robin", "david", "scott",
	"carl", "leonhard", "isaac", "gottfried", "pierre",
	"srinivasa", "georg", "blaise", "rene", "augustin",
	"joseph", "william", "hypatia", "maryam", "paul",
	"kurt", "alonzo",
}

var lastNames = []string{
	"turing", "vonneumann", "knuth",
	"shannon", "torvalds", "dijkstra", "ritchie",
	"stroustrup", "gosling", "liskov",
	"page", "brin", "minsky", "mccarthy", "stallman",
	"cerf", "sutherland", "allen", "bengio", "hinton",
	"lecun", "lamport", "aho", "hoare",
	"gauss", "euler", "newton", "leibniz", "fermat",
	"riemann", "poincare", "hilbert", "noether", "kovalevskaya",
	"ramanujan", "cantor", "pascal", "descartes", "cauchy",
	"fourier", "hamilton", "hypatia", "mirzakhani", "erdos",
	"godel", "church", "wiener", "nash", "mandelbrot", "marx",
	"kolmogorov", "banach", "grothendieck", "tao", "perelman",
}

var domains = []string{
	"mit.edu", "stanford.edu", "cambridge.ac.uk", "princeton.edu", "caltech.edu",
	"bell-labs.com", "turing.ac.uk", "cern.ch", "acm.org", "ieee.org",
	"harvard.edu", "ox.ac.uk", "ethz.ch", "berkeley.edu", "cmu.edu",
	"inria.fr", "mpg.de", "yale.edu", "cornell.edu", "ias.edu",
}

func generateStrValue(label query.Label, index int, r *rand.Rand) string {
	first := firstNames[r.Intn(len(firstNames))]
	last := lastNames[r.Intn(len(lastNames))]

	switch label {
	case "Person", "User":
		return fmt.Sprintf("%s-%s-%d", first, last, index)
	case "Email":
		domain := domains[r.Intn(len(domains))]
		return fmt.Sprintf("%s.%s%d@%s", first, last, index, domain)
	default:
		return fmt.Sprintf("%s-%d", label, index)
	}
}

func generateNodeValue(spec NodeLabelSpec, index int, r *rand.Rand) query.Value {
	switch spec.ValueType {
	case query.TypeString:
		return query.Val(generateStrValue(spec.Label, index, r))
	case query.TypeInt64:
		return query.Val(int64(index))
	case query.TypeFloat64:
		return query.Val(float64(index))
	case query.TypeBool:
		return query.Val(index%2 == 0)
	default:
		return query.Val(fmt.Sprintf("%s-%d", spec.Label, index))
	}
}
