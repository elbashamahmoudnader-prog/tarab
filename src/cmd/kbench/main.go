package main
import ("fmt";"time";"organ/engine")
func main(){
 e:=engine.New()
 e.St.RhythmOn=true
 for k:=0;k<6;k++{ e.Lock(); e.StartKeyPublic(fmt.Sprint("k",k), engine.KeyRes{Step:k*3}); e.Unlock() }
 buf:=make([]float32,2*512)
 t:=time.Now(); var mx time.Duration
 for i:=0;i<200;i++{ t0:=time.Now(); e.Render(buf); if d:=time.Since(t0);d>mx{mx=d} }
 fmt.Println("200x512 frames (2.3s audio) took",time.Since(t),"worst block",mx)
}
