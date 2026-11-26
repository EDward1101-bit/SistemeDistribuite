package main

import (
	"bufio"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Message reprezinta un mesaj transmis intre noduri in Runda 1 sau 2
type Message struct {
	SenderID int
	Round    int // 1 pentru starea curenta, 2 pentru valoarea Tie
	Value    int // 0 sau 1
}

type Node struct {
	id          int
	x           int // starea curenta x_i(t)
	s           int
	n           int  // numarul de noduri din sistem
	isByzantine bool // comportamentul la iteratia curenta
	inbox       chan Message
}

func readLineInts(scanner *bufio.Scanner) []int {
	if !scanner.Scan() {
		return nil
	}
	line := strings.TrimSpace(scanner.Text())
	fields := strings.Fields(line)

	if len(fields) == 1 && len(fields[0]) > 1 {
		res := make([]int, len(fields[0]))
		for i, ch := range fields[0] {
			res[i] = int(ch - '0')
		}
		return res
	}

	res := make([]int, len(fields))
	for i, f := range fields {
		val, _ := strconv.Atoi(f)
		res[i] = val
	}
	return res
}

func Bcast(sender *Node, round int, value int, nodes []*Node) {
	msg := Message{
		SenderID: sender.id,
		Round:    round,
		Value:    value,
	}
	for _, dest := range nodes {
		dest.inbox <- msg
	}
}

// nodul bizantin trimite valori aleatorii/contradictorii catre fiecare nod
func MaliciousBcastState(sender *Node, nodes []*Node, rng *rand.Rand) {
	for _, dest := range nodes {
		msg := Message{
			SenderID: sender.id,
			Round:    1,
			Value:    rng.Intn(2), // valoare binara aleator{0, 1}
		}
		dest.inbox <- msg
	}
}


func MaliciousBcastTie(sender *Node, nodes []*Node, rng *rand.Rand) {
	for _, dest := range nodes {
		msg := Message{
			SenderID: sender.id,
			Round:    2,
			Value:    rng.Intn(2), // valoare binara aleator{0, 1}
		}
		dest.inbox <- msg
	}
}

// calc Maj(U) si frecventa mult(t)
func computeMajority(values []int, n int) (int, int) {
	ones := 0
	for _, v := range values {
		if v == 1 {
			ones++
		}
	}
	zeros := n - ones

	// Maj(U) = 1 daca numarul de 1 >= floor(n/2) + 1, altfel 0
	if ones >= n/2+1 {
		return 1, ones
	}
	return 0, zeros
}

// asigura executia sincrona pe runde intre goroutine-uri
type SyncBarrier struct {
	n     int
	count int
	mu    sync.Mutex
	cond  *sync.Cond
}

func NewSyncBarrier(n int) *SyncBarrier {
	b := &SyncBarrier{n: n}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *SyncBarrier) Wait() {
	b.mu.Lock()
	b.count++
	if b.count == b.n {
		b.count = 0
		b.cond.Broadcast()
	} else {
		b.cond.Wait()
	}
	b.mu.Unlock()
}


func runNode(node *Node, nodes []*Node, barrier *SyncBarrier, wg *sync.WaitGroup) {
	defer wg.Done()
	rng := rand.New(rand.NewSource(time.Now().UnixNano() + int64(node.id)*1000))

	for t := 0; t <= node.s+1; t++ {
		
		if node.isByzantine {
			MaliciousBcastState(node, nodes, rng)
		} else {
			Bcast(node, 1, node.x, nodes)
		}

		// Receptionam n mesaje din Runda 1
		received := make([]int, 0, node.n)
		for len(received) < node.n {
			msg := <-node.inbox
			if msg.Round == 1 {
				received = append(received, msg.Value)
			}
		}

		barrier.Wait()

		majority, mult := computeMajority(received, node.n)

		leaderID := t % node.n
		if node.id == leaderID {
			if node.isByzantine {
				MaliciousBcastTie(node, nodes, rng)
			} else {
				Bcast(node, 2, majority, nodes)
			}
		}

		// Receptionam valoarea Tie de la liderul fazei P_t
		tieMsg := <-node.inbox
		tie := tieMsg.Value

		
		if float64(mult) > float64(node.n)/2.0+float64(node.s) {
			node.x = majority
		} else {
			node.x = tie
		}

		
		barrier.Wait()
	}
}

func main() {
	scanner := bufio.NewScanner(os.Stdin)

	header := readLineInts(scanner)
	if len(header) < 2 {
		return
	}
	n, s := header[0], header[1]

	if n <= 4*s {
		fmt.Fprintf(os.Stderr, "Eroare: conditia n > 4s nu este respectata (n=%d, s=%d)\n", n, s)
		return
	}

	v := readLineInts(scanner)
	if len(v) < n {
		fmt.Fprintf(os.Stderr, "Eroare: numar insuficient de stari initiale\n")
		return
	}


	nodes := make([]*Node, n)
	for i := 0; i < n; i++ {
		nodes[i] = &Node{
			id:          i,
			x:           v[i],
			s:           s,
			n:           n,
			isByzantine: false,
			inbox:       make(chan Message, 2*n),
		}
	}

	// Selectam aleatoriu s noduri care vor avea comportament bizantin
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	perm := rng.Perm(n)
	for i := 0; i < s; i++ {
		nodes[perm[i]].isByzantine = true
	}

	barrier := NewSyncBarrier(n)
	var wg sync.WaitGroup
	wg.Add(n)

	for i := 0; i < n; i++ {
		go runNode(nodes[i], nodes, barrier, &wg)
	}

	wg.Wait()

	// Afisam valoarea finala de consens a nodurilor corecte
	for i := 0; i < n; i++ {
		if !nodes[i].isByzantine {
			fmt.Println(nodes[i].x)
			break
		}
	}
}