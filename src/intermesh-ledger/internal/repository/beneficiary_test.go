package repository

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestVerificationBudgetIsBoundedConcurrentAndExpires(t *testing.T) {
	var budget verificationBudget
	identity := admissionIdentity()
	var mu sync.Mutex
	allowed := 0
	var wg sync.WaitGroup
	for i := 0; i < 80; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if budget.allow(identity) {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 20 {
		t.Fatalf("concurrent budget allowed %d", allowed)
	}
	budget.entries[[2]string{identity.Issuer, identity.Subject}] = verificationEntry{until: time.Now().Add(-time.Second), count: 20}
	if !budget.allow(identity) {
		t.Fatal("expired quota not released")
	}
	for i := 1; i < 4096; i++ {
		identity.Subject = fmt.Sprint(i)
		if !budget.allow(identity) {
			t.Fatal("premature capacity rejection")
		}
	}
	identity.Subject = "overflow"
	if budget.allow(identity) || len(budget.entries) != 4096 {
		t.Fatal("unbounded identity entries")
	}
}
