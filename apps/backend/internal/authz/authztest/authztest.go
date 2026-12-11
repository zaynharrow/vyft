// Package authztest fakes SubjectAccessReviews on a fake clientset with a
// small rule list, so tests can exercise authorization without an API
// server.
package authztest

import (
	"slices"
	"sync/atomic"

	authorizationv1 "k8s.io/api/authorization/v1"
	"k8s.io/apimachinery/pkg/runtime"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8stesting "k8s.io/client-go/testing"
)

// Any matches every value of a Rule field.
const Any = "*"

// Rule allows a subject to do something. Empty fields other than Subject
// match only empty values; use Any to match everything.
type Rule struct {
	// Subject is a username or group.
	Subject     string
	Verb        string
	Group       string
	Resource    string
	Subresource string
	Namespace   string
}

// Policy is the set of allowed actions. Everything else is denied.
type Policy []Rule

// Calls counts SubjectAccessReviews served.
type Calls struct{ n atomic.Int64 }

// Count returns the number of reviews served.
func (c *Calls) Count() int64 { return c.n.Load() }

// Install answers SubjectAccessReviews on cs from policy.
func Install(cs *k8sfake.Clientset, policy Policy) *Calls {
	calls := &Calls{}
	cs.PrependReactor("create", "subjectaccessreviews", func(action k8stesting.Action) (bool, runtime.Object, error) {
		calls.n.Add(1)
		review, _ := action.(k8stesting.CreateAction).GetObject().(*authorizationv1.SubjectAccessReview)
		out := review.DeepCopy()
		out.Status.Allowed = policy.allows(review.Spec)
		return true, out, nil
	})
	return calls
}

func (p Policy) allows(spec authorizationv1.SubjectAccessReviewSpec) bool {
	attrs := spec.ResourceAttributes
	if attrs == nil {
		return false
	}
	subjects := append([]string{spec.User}, spec.Groups...)
	for _, r := range p {
		if !slices.Contains(subjects, r.Subject) {
			continue
		}
		if match(r.Verb, attrs.Verb) && match(r.Group, attrs.Group) && match(r.Resource, attrs.Resource) &&
			match(r.Subresource, attrs.Subresource) && match(r.Namespace, attrs.Namespace) {
			return true
		}
	}
	return false
}

func match(pattern, value string) bool {
	return pattern == Any || pattern == value
}
