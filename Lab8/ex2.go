package main

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
)

// tipuri de mesaje
const (
	ReadReq     = iota // R1
	ReadResp           // R2
	WriteReq           // W1
	TransferReq        // W2
	TransferResp
	NewPrimary
	WriteDone // W3
	SyncReq
	Update // W4
	Ack    // W5
	SyncDone
	Stop
)

type Message struct {
	Type   int
	From   int
	Value  int
	Client chan Message // unde raspundem clientului
}

type Node struct {
	id      int
	x       int // copia locala
	primary int // cine e primar acum
	inbox   chan Message
}

func runNode(node *Node, nodes []*Node, wg *sync.WaitGroup) {
	defer wg.Done()

	for {
		msg := <-node.inbox

		switch msg.Type {
		case ReadReq:
			msg.Client <- Message{Type: ReadResp, From: node.id, Value: node.x}

		case WriteReq:
			if node.primary != node.id {
				// cerem x de la primarul vechi
				nodes[node.primary].inbox <- Message{Type: TransferReq, From: node.id}

				for {
					m := <-node.inbox
					if m.Type == TransferResp {
						node.x = m.Value
						break
					}
				}
				node.primary = node.id

				// anuntam restul nodurilor
				for _, dest := range nodes {
					if dest.id != node.id {
						dest.inbox <- Message{Type: NewPrimary, From: node.id}
					}
				}
			}

			// scriem doar local, backup-urile se actualizeaza la SYNC
			node.x = msg.Value
			msg.Client <- Message{Type: WriteDone, From: node.id}

		case TransferReq:
			node.primary = msg.From
			nodes[msg.From].inbox <- Message{Type: TransferResp, From: node.id, Value: node.x}

		case NewPrimary:
			node.primary = msg.From

		case SyncReq:
			if node.primary != node.id {
				// nu suntem primar, trimitem mai departe
				nodes[node.primary].inbox <- msg
				continue
			}

			for _, dest := range nodes {
				if dest.id != node.id {
					dest.inbox <- Message{Type: Update, From: node.id, Value: node.x}
				}
			}

			acks := 0
			for acks < len(nodes)-1 {
				m := <-node.inbox
				if m.Type == Ack {
					acks++
				}
			}
			msg.Client <- Message{Type: SyncDone, From: node.id}

		case Update:
			node.x = msg.Value
			nodes[msg.From].inbox <- Message{Type: Ack, From: node.id}

		case Stop:
			return
		}
	}
}

func readLineFields(scanner *bufio.Scanner) []string {
	if !scanner.Scan() {
		return nil
	}
	return strings.Fields(strings.TrimSpace(scanner.Text()))
}

func main() {
	scanner := bufio.NewScanner(os.Stdin)

	header := readLineFields(scanner)
	if len(header) < 2 {
		return
	}
	n, _ := strconv.Atoi(header[0])
	m, _ := strconv.Atoi(header[1])

	nodes := make([]*Node, n)
	for i := 0; i < n; i++ {
		nodes[i] = &Node{
			id:      i,
			x:       0,
			primary: 0,
			inbox:   make(chan Message, n),
		}
	}

	var wg sync.WaitGroup
	wg.Add(n)
	for i := 0; i < n; i++ {
		go runNode(nodes[i], nodes, &wg)
	}

	client := make(chan Message)

	for k := 0; k < m; k++ {
		op := readLineFields(scanner)
		if len(op) == 0 {
			continue
		}

		switch op[0] {
		case "R":
			id, _ := strconv.Atoi(op[1])
			nodes[id].inbox <- Message{Type: ReadReq, Client: client}
			resp := <-client
			fmt.Println(resp.Value)
		case "W":
			id, _ := strconv.Atoi(op[1])
			val, _ := strconv.Atoi(op[2])
			nodes[id].inbox <- Message{Type: WriteReq, Value: val, Client: client}
			<-client
		case "SYNC":
			// trimitem la nodul 0, el stie cine e primar
			nodes[0].inbox <- Message{Type: SyncReq, Client: client}
			<-client
		}
	}

	for i := 0; i < n; i++ {
		nodes[i].inbox <- Message{Type: Stop}
	}
	wg.Wait()
}
