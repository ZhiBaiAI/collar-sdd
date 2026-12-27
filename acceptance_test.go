package collar

import (
	"slices"
	"strings"
	"testing"
)

func TestAcceptanceOrderSubtotal(t *testing.T) {
	p := projectRepo(t)
	p.cfg.Validation["fast"] = []job{{Name: "订单小计", Kind: "acceptance", Paths: patterns{"src/**"}, Cmd: "go run src/subtotal.go 3 15"}}
	p.save()
	p.cli("hooks")
	p.cli("doctor")
	const file = "src/subtotal.go"
	const program = `package main
import ("fmt"; "os"; "strconv")
func main(){
 quantity,_:=strconv.Atoi(os.Args[1])
 price,_:=strconv.Atoi(os.Args[2])
 subtotal:=quantity+price
 fmt.Println(subtotal)
 if subtotal!=45 {os.Exit(1)}
}`
	p.put(file, program)
	r := p.report(false, "verify", "fast")
	if r.Summary["acceptance"].Failed != 1 || *r.Jobs[0].Exit == 0 || strings.TrimSpace(r.Jobs[0].Stdout) != "18" {
		t.Fatal(r.verification)
	}
	p.put(file, strings.Replace(program, "quantity+price", "quantity*price", 1))
	p.cli("init", "--yes")
	r = p.report(true, "verify", "fast")
	if r.Summary["acceptance"].Passed != 1 || strings.TrimSpace(r.Jobs[0].Stdout) != "45" || !slices.Equal(r.Jobs[0].Matched, []string{file}) {
		t.Fatal(r.verification)
	}
	if p.git("ls-files", "--stage") != "" {
		t.Fatal("changed staged files")
	}
}
