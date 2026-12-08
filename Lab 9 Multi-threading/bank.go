package main

import (
	"fmt"
	"sync"
	"time"
)

// =====================================================================
// Shared state
// =====================================================================

var (
	balance  = 1000     // the customer's account balance
	mu       sync.Mutex // Task 6: protects balance
	useMutex = true     // Task 7: switch the mutex on/off to compare
)

func lock() {
	if useMutex {
		mu.Lock()
	}
}

func unlock() {
	if useMutex {
		mu.Unlock()
	}
}

// =====================================================================
// Task 3: basic withdraw (no concurrency needed to call it)
// =====================================================================

// withdraw reduces the account balance by amount.
// It reads the balance, "processes" for a moment, then writes the new value.
// That gap between read and write is where a race condition can happen.
func withdraw(amount int, source string) {
	lock()
	defer unlock()

	current := balance
	if current < amount {
		fmt.Printf("  [%-15s] DECLINED  withdraw $%d (balance $%d)\n", source, amount, current)
		return
	}
	time.Sleep(10 * time.Millisecond) // simulate bank processing time
	balance = current - amount
	fmt.Printf("  [%-15s] withdrew  $%d -> balance $%d\n", source, amount, balance)
}

// =====================================================================
// Task 7.1: deposit
// =====================================================================

func deposit(amount int, source string) {
	lock()
	defer unlock()

	current := balance
	time.Sleep(10 * time.Millisecond) // simulate bank processing time
	balance = current + amount
	fmt.Printf("  [%-15s] deposited $%d -> balance $%d\n", source, amount, balance)
}

// =====================================================================
// Task 5: channels + a single transaction processor (double-entry)
// =====================================================================

type Transaction struct {
	Amount     int
	Source     string // "ATM", "Phone Transfer", "Online Purchase", ...
	CustomerID string
}

// processor is the ONLY goroutine that touches the ledger, so it needs no mutex.
func processor(requests <-chan Transaction, customerBalances map[string]int, bankBalance *int, done chan<- bool) {
	for tx := range requests {
		if customerBalances[tx.CustomerID] < tx.Amount {
			fmt.Printf("  REJECTED:  %-15s $%d for %s | insufficient funds ($%d)\n",
				tx.Source, tx.Amount, tx.CustomerID, customerBalances[tx.CustomerID])
			continue
		}
		customerBalances[tx.CustomerID] -= tx.Amount // debit the customer
		*bankBalance += tx.Amount                    // credit the bank
		fmt.Printf("  CONFIRMED: %-15s $%d for %s | customer $%d | bank $%d\n",
			tx.Source, tx.Amount, tx.CustomerID, customerBalances[tx.CustomerID], *bankBalance)
	}
	done <- true // channel closed: all requests handled
}

// =====================================================================
// main
// =====================================================================

func main() {
	// ---------- Task 3: sequential ----------
	fmt.Println("=== Task 3: sequential withdrawals ===")
	balance = 1000
	withdraw(700, "Phone Transfer")
	withdraw(500, "ATM") // declined: only $300 left
	fmt.Printf("Final balance: $%d\n\n", balance)

	// ---------- Tasks 4 + 6: goroutines, Mutex, WaitGroup ----------
	fmt.Println("=== Tasks 4 & 6: concurrent withdrawals (Mutex + WaitGroup) ===")
	balance = 1000
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); withdraw(700, "Phone Transfer") }()
	go func() { defer wg.Done(); withdraw(500, "ATM") }()
	wg.Wait() // don't exit until both goroutines finish
	fmt.Printf("Final balance: $%d (one of them must be declined)\n\n", balance)

	// ---------- Task 5: channel-based processor ----------
	fmt.Println("=== Task 5: transactions through a channel ===")
	customerBalances := map[string]int{"C001": 1000}
	bankBalance := 0
	requests := make(chan Transaction)
	done := make(chan bool)

	go processor(requests, customerBalances, &bankBalance, done)

	var senders sync.WaitGroup
	for _, tx := range []Transaction{
		{700, "Phone Transfer", "C001"},
		{500, "ATM", "C001"},
		{50, "Online Purchase", "C001"}, // Task 7.2: third transaction
	} {
		senders.Add(1)
		go func(t Transaction) { defer senders.Done(); requests <- t }(tx)
	}
	senders.Wait()
	close(requests)
	<-done
	fmt.Printf("Ledger check: customer $%d + bank $%d = $%d (always 1000)\n\n",
		customerBalances["C001"], bankBalance, customerBalances["C001"]+bankBalance)

	// ---------- Task 7: deposit + third transaction, with vs without Mutex ----------
	for _, m := range []bool{true, false} {
		useMutex = m
		balance = 1000
		fmt.Printf("=== Task 7: Phone 700 + ATM 500 + Salary Deposit 1000, Mutex = %v ===\n", m)

		var wg sync.WaitGroup
		wg.Add(3)
		go func() { defer wg.Done(); withdraw(700, "Phone Transfer") }()
		go func() { defer wg.Done(); withdraw(500, "ATM") }()
		go func() { defer wg.Done(); deposit(1000, "Salary Deposit") }()
		wg.Wait()

		fmt.Printf("Final balance: $%d\n", balance)
		if m {
			fmt.Print("(Correct: 1000 + 1000 - money actually withdrawn)\n\n")
		} else {
			fmt.Print("(WRONG: goroutines overwrote each other's updates - a race condition)\n\n")
		}
	}
}