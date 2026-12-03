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
	ReadReq   = iota // R1
	ReadResp         // R2
	WriteReq         // W1
	Forward          // W2
	Update           // W3
	Ack              // W4
	WriteDone        // W5
	Stop
)

type Message struct {
	Type   int
	From   int
	Value  int
	Client chan Message // unde raspundem clientului
}

type Node struct {
	id    int
	x     int // copia locala
	inbox chan Message
}

const primaryID = 0

// primarul scrie local, trimite update la backup-uri si asteapta ack de la toate
func primaryWrite(node *Node, nodes []*Node, val int) {
	node.x = val
	for _, dest := range nodes {
		if dest.id != node.id {
			dest.inbox <- Message{Type: Update, From: node.id, Value: val}
		}
	}

	acks := 0
	for acks < len(nodes)-1 {
		msg := <-node.inbox
		if msg.Type == Ack {
			acks++
		}
	}
}

func runNode(node *Node, nodes []*Node, wg *sync.WaitGroup) {
	defer wg.Done()

	for {
		msg := <-node.inbox

		switch msg.Type {
		case ReadReq:
			msg.Client <- Message{Type: ReadResp, From: node.id, Value: node.x}

		case WriteReq:
			if node.id == primaryID {
				primaryWrite(node, nodes, msg.Value)
				msg.Client <- Message{Type: WriteDone, From: node.id}
			} else {
				// trimitem cererea la primar
				nodes[primaryID].inbox <- Message{Type: Forward, From: node.id, Value: msg.Value}

				// asteptam W5 (intre timp vine si update-ul de la primar)
				for {
					m := <-node.inbox
					if m.Type == Update {
						node.x = m.Value
						nodes[primaryID].inbox <- Message{Type: Ack, From: node.id}
					} else if m.Type == WriteDone {
						break
					}
				}
				msg.Client <- Message{Type: WriteDone, From: node.id}
			}

		case Forward:
			primaryWrite(node, nodes, msg.Value)
			nodes[msg.From].inbox <- Message{Type: WriteDone, From: node.id}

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
			id:    i,
			x:     0,
			inbox: make(chan Message, n),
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
		id, _ := strconv.Atoi(op[1])

		switch op[0] {
		case "R":
			nodes[id].inbox <- Message{Type: ReadReq, Client: client}
			resp := <-client
			fmt.Println(resp.Value)
		case "W":
			val, _ := strconv.Atoi(op[2])
			nodes[id].inbox <- Message{Type: WriteReq, Value: val, Client: client}
			<-client
		}
	}

	for i := 0; i < n; i++ {
		nodes[i].inbox <- Message{Type: Stop}
	}
	wg.Wait()
}
