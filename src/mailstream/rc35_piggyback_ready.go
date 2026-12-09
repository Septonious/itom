package mailstream

// Extend the held-prefix experiment to a nonblocking prefix of the already
// admitted feedback queue. No timer, additional slot, or new acceptance.
// The held carry is older than queue contents and cannot be overtaken.
func rc35PiggybackReady(urgent,pending []mailWork,carry *mailWork,queue <-chan mailWork)([]mailWork,[]mailWork,*mailWork) {
 if len(urgent)==0||len(urgent)>=16{return urgent,pending,carry}
 base:=len(urgent)
 urgent,pending=rc35PiggybackAccepted(urgent,pending)
 if len(pending)>0{return urgent,pending,carry}
 _,id,_,err:=parseHeader(urgent[0].body)
 if err!=nil||urgent[0].target==nil{return urgent,pending,carry}
 used,extra:=6,0
 for i,w:=range urgent {
  n:=4+len(w.body)
  used+=n
  if i>=base{extra+=n}
 }
 fits:=func(w mailWork)bool {
  _,nextID,_,e:=parseHeader(w.body)
  n:=4+len(w.body)
  return len(urgent)<16&&w.feedback&&!w.recovery&&w.target==urgent[0].target&&e==nil&&id==nextID&&used+n<=maxMailPlain&&extra+n<=8<<10
 }
 add:=func(w mailWork){
  n:=4+len(w.body)
  used+=n
  extra+=n
  urgent=append(urgent,w)
 }
 if carry!=nil{
  if !fits(*carry){return urgent,pending,carry}
  add(*carry)
  carry=nil
 }
 for len(urgent)<16&&used<maxMailPlain&&extra<8<<10 {
  select{
  case w,ok:=<-queue:
   if !ok{return urgent,pending,carry}
   if !fits(w){return urgent,pending,&w}
   add(w)
  default:return urgent,pending,carry
  }
 }
 return urgent,pending,carry
}
