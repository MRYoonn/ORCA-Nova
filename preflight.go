package main

import (
 "fmt"
 "math"
 "path/filepath"
 "regexp"
 "strconv"
 "strings"
)

type PreflightStage struct {
 Name string `json:"name"`
 Input string `json:"input"`
 Source string `json:"source"`
 Atoms int `json:"atoms,omitempty"`
 Charge int `json:"charge"`
 Multiplicity int `json:"multiplicity"`
 Electrons int `json:"electrons,omitempty"`
}
type PreflightReport struct {
 OK bool `json:"ok"`
 Errors []string `json:"errors"`
 Warnings []string `json:"warnings"`
 Stages []PreflightStage `json:"stages"`
}
var (
 xyzHeader = regexp.MustCompile(`(?im)^\s*\*\s+xyzfile\s+([+-]?\d+)\s+(\d+)\s+(\S+)`)
 palPattern = regexp.MustCompile(`(?im)^\s*nprocs\s+(\d+)`)
 maxcorePattern = regexp.MustCompile(`(?im)^\s*%maxcore\s+(\d+)`)
 atomicNumbers = makeAtomicNumbers()
)
func makeAtomicNumbers() map[string]int {
 symbols:=strings.Fields("H He Li Be B C N O F Ne Na Mg Al Si P S Cl Ar K Ca Sc Ti V Cr Mn Fe Co Ni Cu Zn Ga Ge As Se Br Kr Rb Sr Y Zr Nb Mo Tc Ru Rh Pd Ag Cd In Sn Sb Te I Xe Cs Ba La Ce Pr Nd Pm Sm Eu Gd Tb Dy Ho Er Tm Yb Lu Hf Ta W Re Os Ir Pt Au Hg Tl Pb Bi Po At Rn Fr Ra Ac Th Pa U Np Pu Am Cm Bk Cf Es Fm Md No Lr Rf Db Sg Bh Hs Mt Ds Rg Cn Nh Fl Mc Lv Ts Og")
 result:=make(map[string]int,len(symbols))
 for i,sym:=range symbols { result[sym]=i+1 }
 return result
}
func parseXYZAtoms(data string)(int,int,error){
 lines:=strings.Split(strings.ReplaceAll(data,"\r\n","\n"),"\n")
 if len(lines)<3 { return 0,0,fmt.Errorf("XYZ 원자 수와 주석 행이 필요합니다") }
 count,err:=strconv.Atoi(strings.TrimSpace(lines[0]))
 if err!=nil || count<1 || count>50000 { return 0,0,fmt.Errorf("XYZ 첫 줄의 원자 수가 올바르지 않습니다") }
 if len(lines)<count+2 { return 0,0,fmt.Errorf("XYZ에 %d개 원자의 좌표가 모두 없습니다",count) }
 electrons:=0
 for i:=0;i<count;i++{
  fields:=strings.Fields(lines[i+2])
  if len(fields)<4 { return 0,0,fmt.Errorf("XYZ %d번 원자의 원소와 좌표 3개가 필요합니다",i+1) }
  el:=fields[0]
  if len(el)>2 { return 0,0,fmt.Errorf("XYZ %d번 원소를 인식하지 못했습니다: %s",i+1,el) }
  el=strings.ToUpper(el[:1])+strings.ToLower(el[1:])
  z,ok:=atomicNumbers[el]
  if !ok { return 0,0,fmt.Errorf("XYZ %d번 원소를 인식하지 못했습니다: %s",i+1,fields[0]) }
  electrons+=z
  for _,raw:=range fields[1:4] {
   v,e:=strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(raw,"D","E"),"d","e"),64)
   if e!=nil||math.IsNaN(v)||math.IsInf(v,0){return 0,0,fmt.Errorf("XYZ %d번 원자 좌표는 유한한 숫자여야 합니다",i+1)}
  }
 }
 return count,electrons,nil
}
func preflight(req RunRequest) PreflightReport {
 r:=PreflightReport{OK:true,Errors:[]string{},Warnings:[]string{},Stages:[]PreflightStage{}}
 bad:=func(s string){r.Errors=append(r.Errors,s);r.OK=false}
 if len(req.Files)==0||len(req.Files)>80||len(req.Stages)==0||len(req.Stages)>30{bad("파일은 1–80개, 실행 단계는 1–30개여야 합니다");return r}
 req=normalizeORCARequest(req)
 files:=map[string]string{}
 for _,f:=range req.Files{
  ext:=strings.ToLower(filepath.Ext(f.Name));key:=strings.ToLower(f.Name)
  if !safeName(f.Name)||(ext!=".xyz"&&ext!=".inp"&&!referenceFileExtension(ext)){bad("잘못된 파일 이름: "+f.Name);continue}
  if _,ok:=files[key];ok{bad("중복 파일: "+f.Name)}
  if len(f.bytes())>jobFileSizeLimit(ext){bad(fmt.Sprintf("파일 크기 %d MiB 초과: %s",jobFileSizeLimit(ext)>>20,f.Name))}
  if f.Data!=nil&&(!referenceFileExtension(ext)||len(f.Data)==0||f.Content!=""){bad("지원하지 않는 바이너리 입력: "+f.Name)}
  if ext==".gbw"&&len(f.Data)==0{bad("GBW는 원본 바이너리로 등록하세요: "+f.Name)}
  if referenceFileExtension(ext)&&len(f.bytes())==0{bad("빈 참조 파일: "+f.Name)}
  files[key]=f.Content
 }
 type geometry struct{atoms,electrons int}
 geometries:=map[string]geometry{}
 for _,f:=range req.Files {
  if strings.EqualFold(filepath.Ext(f.Name),".xyz"){
   n,z,err:=parseXYZAtoms(f.Content)
   if err!=nil{bad(f.Name+": "+err.Error())}else{geometries[strings.ToLower(f.Name)]=geometry{n,z}}
  }
 }
 if err:=validateHATRequest(req,files);err!=nil{bad(err.Error())}
 earlier:=map[string]Stage{}
 artifacts:=map[string]bool{}
 for i,st:=range req.Stages {
  prefix:=fmt.Sprintf("%d단계 (%s): ",i+1,st.Name)
  out:=PreflightStage{Name:st.Name,Input:st.Input,Source:st.Source}
  if !safeName(st.Input)||!strings.EqualFold(filepath.Ext(st.Input),".inp"){bad(prefix+"INP 파일명이 잘못됐습니다")}
  if _,duplicate:=earlier[strings.ToLower(st.Input)];duplicate {bad(prefix+"중복 실행 INP")}
  inp,hasInput:=files[strings.ToLower(st.Input)]
  if !hasInput{bad(prefix+"INP 누락: "+st.Input)}
  if !safeName(st.Source)||!strings.EqualFold(filepath.Ext(st.Source),".xyz"){bad(prefix+"XYZ 파일명이 잘못됐습니다")}
  matched:=false
  if hasInput {
   k:=keywordLine(inp)
   refs,err:=stageReferences(inp)
   if err!=nil{bad(prefix+err.Error())}
   if req.Triplet!=nil&&len(refs)>0&&!tripAllowInternalMORead(req,st,inp){bad(prefix+"Triplet은 승인된 내부 GBW만 사용할 수 있습니다")}
   for _,name:=range refs{
    key:=strings.ToLower(name)
    if _,uploaded:=files[key];!uploaded&&(!artifacts[key]||(req.Triplet==nil&&strings.HasSuffix(key,".gbw"))){bad(prefix+"등록되거나 선행 단계에서 생성되는 참조가 아닙니다: "+name)}
   }
   stem:=strings.ToLower(stageStem(st.Input))
   for name:=range files{
    if name==stem+".gbw"||name==stem+".hess"||stageCube(name,stem){bad(prefix+"참조 파일이 ORCA 산출물과 충돌합니다: "+name)}
   }
   artifacts[stem+".gbw"]=true
   if k["freq"]||k["anfreq"]||k["numfreq"]{artifacts[stem+".hess"]=true}
   if generated:=stageGeometry(st);generated!=""{artifacts[strings.ToLower(generated)]=true}
   if err:=validateTDGradientMethod(inp,k);err!=nil{bad(prefix+err.Error())}
   if k["m062x"]&&k["d4"] {bad(prefix+"M06-2X (M062X) / D4 조합은 ORCA 6에서 지원되지 않습니다. Dispersion을 None 또는 D3ZERO로 변경하세요.")}
   if k["m062x"]&&!k["defgrid3"] {
    r.Warnings=append(r.Warnings,prefix+"M062X는 적분 격자에 민감합니다. DEFGRID3를 검토하세요.")
   }
   if duplicateORCAFunctional(inp) {bad(prefix+"Functional을 하나만 지정하세요.")}
   if err:=validateGloriusDeclaration(st,inp,earlier,files);err!=nil{bad(prefix+err.Error())}
   if generated:=stageGeometry(st);generated!=""{if _,exists:=files[strings.ToLower(generated)];exists{bad(prefix+"산출 XYZ 이름이 등록 파일과 충돌합니다: "+generated)}}
   m:=xyzHeader.FindStringSubmatch(inp)
   if m==nil{r.Warnings=append(r.Warnings,prefix+"* xyzfile 문장이 보이지 않습니다. 직접 수정한 INP를 검토하세요.")}
   if m!=nil{
    matched=true
    out.Charge,_=strconv.Atoi(m[1]);out.Multiplicity,_=strconv.Atoi(m[2])
    requested:=strings.Trim(m[3],`"'`)
    if !strings.EqualFold(requested,st.Source){bad(prefix+"INP의 XYZ ("+requested+")와 실행 요청 ("+st.Source+")이 다릅니다")}
    if out.Multiplicity<1{bad(prefix+"Multiplicity는 1 이상이어야 합니다")}
   }
   procs:=palPattern.FindStringSubmatch(inp);memory:=maxcorePattern.FindStringSubmatch(inp)
   if procs!=nil&&memory!=nil{
    p,_:=strconv.Atoi(procs[1]);m,_:=strconv.Atoi(memory[1])
    if p<1||m<1{bad(prefix+"nprocs 및 %maxcore는 양수여야 합니다")}
    if int64(p)*int64(m)>60*1024 {r.Warnings=append(r.Warnings,prefix+"nprocs × %maxcore가 60GB를 초과합니다. 실제 RAM을 확인하세요.")}
   }
  }
  g,found:=geometries[strings.ToLower(st.Source)]
  if !found{bad(prefix+"XYZ가 없고 앞선 단계에서도 생성되지 않습니다: "+st.Source)}
  if found{
   out.Atoms=g.atoms;out.Electrons=g.electrons-out.Charge
   if out.Electrons<=0{bad(prefix+"Charge 적용 후 전자 수가 0 이하입니다")}
   if matched&&out.Multiplicity>0&&out.Electrons>0 {
    if out.Electrons%2!=(out.Multiplicity-1)%2{bad(prefix+fmt.Sprintf("전자 %d개와 Multiplicity %d의 홀짝성이 맞지 않습니다",out.Electrons,out.Multiplicity))}
    if out.Multiplicity>out.Electrons+1{bad(prefix+"Multiplicity가 전자 수에 비해 너무 큽니다")}
   }
  }
  r.Stages=append(r.Stages,out)
  if generated:=stageGeometry(st);generated!=""&&found{geometries[strings.ToLower(generated)]=g}
  earlier[strings.ToLower(st.Input)]=st
 }
 return r
}

var tdGradientBlock = regexp.MustCompile("(?im)^[\\t ]*%tddft\\b")
var metaLibXCDefinition = regexp.MustCompile("(?im)^[\\t ]*(?:exchange[\\t ]+hyb_mgga_x_m06_2x|functional[\\t ]+hyb_mgga_xc_tpssh)\\b")

// Reject known incompatible native meta-GGA TD gradients before any stage runs.
// Ordinary UKS geometry optimization and vertical TD-DFT are unaffected.
func validateTDGradientMethod(inp string,k map[string]bool) error {
 code:=regexp.MustCompile("#[^\\r\\n]*").ReplaceAllString(inp,"")
 if !tdGradientBlock.MatchString(code)||!(k["opt"]||k["tightopt"]||k["looseopt"]||k["normalopt"]||k["verytightopt"]||k["optts"]||k["engrad"]||k["numgrad"]){return nil}
 for _,method:=range []string{"m062x","m06-2x","tpssh","m06","m06l","tpss","r2scan","r2scan-3c","scan","pw6b95"} {
  if k[method] {return fmt.Errorf("TD-DFT Root Opt / %s: ORCA 6의 native meta-GGA gradient는 호환되지 않습니다. M06-2X/TPSSh의 LibXC %%method 정의를 사용하거나 W2/B3를 선택하세요.",method)}
 }
 if metaLibXCDefinition.MatchString(code){
  for _,disp:=range []string{"d2","d3","d3bj","d3zero","d4"} {
   if k[disp]{return fmt.Errorf("TD-DFT LibXC meta-GGA / %s: 명시적 %%method와 분산 보정의 자동 파라미터 조합은 검증되지 않았습니다. Dispersion을 None으로 변경하세요.",disp)}
  }
 }
 return nil
}
