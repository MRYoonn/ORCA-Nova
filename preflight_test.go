package main

import (
 "strconv"
 "strings"
 "testing"
)
const waterXYZ="3\nwater from Avogadro\nO 0 0 0\nH 0.757 0.586 0\nH -0.757 0.586 0\n"
func testReq(charge,mult int) RunRequest {
 inp:="! PBE0 def2-SVP Opt\n%pal\n nprocs 16\nend\n%maxcore 3000\n* xyzfile "+strconv.Itoa(charge)+" "+strconv.Itoa(mult)+" water.xyz\n"
 return RunRequest{Files:[]JobFile{{Name:"water.xyz",Content:waterXYZ},{Name:"water_opt.inp",Content:inp}},Stages:[]Stage{{Name:"S0 Opt",Input:"water_opt.inp",Source:"water.xyz",Opt:true}}}
}
func TestPreflightPass(t *testing.T){
 r:=preflight(testReq(0,1));if !r.OK||r.Stages[0].Atoms!=3||r.Stages[0].Electrons!=10{t.Fatalf("valid XYZ rejected: %+v",r)}
}
func TestPreflightElectronParity(t *testing.T){
 if !preflight(testReq(1,2)).OK{t.Fatal("odd electron doublet should pass")}
 if preflight(testReq(1,1)).OK{t.Fatal("odd electron singlet must fail")}
 if preflight(testReq(0,2)).OK{t.Fatal("even electron doublet must fail")}
 if !preflight(testReq(0,3)).OK{t.Fatal("even electron triplet should pass")}
}
func TestPreflightXYZ(t *testing.T){
 for _,bad:=range []string{"3\nbad\nO 0 0 0\nH 0 0 0\n","1\nbad\nXy 0 0 0\n","1\nbad\nC NaN 0 0\n"}{
  r:=testReq(0,1);r.Files[0].Content=bad;if preflight(r).OK{t.Fatalf("accepted bad XYZ: %q",bad)}
 }
}
func TestPreflightMismatch(t *testing.T){
 r:=testReq(0,1);r.Files[1].Content=strings.Replace(r.Files[1].Content,"water.xyz","other.xyz",1);if preflight(r).OK{t.Fatal("XYZ ref mismatch accepted")}
}
func TestPreflightChained(t *testing.T){
 r:=testReq(0,1)
 r.Files=append(r.Files,JobFile{Name:"t1.inp",Content:"! PBE0 def2-SVP Opt\n* xyzfile 0 3 water_opt.xyz\n"})
 r.Stages=append(r.Stages,Stage{Name:"T1 Opt",Input:"t1.inp",Source:"water_opt.xyz",Opt:true})
 if got:=preflight(r);!got.OK{t.Fatalf("valid chained workflow rejected: %+v",got)}
 r.Stages[0].Opt=false;if preflight(r).OK{t.Fatal("missing prerequisite optimization accepted")}
}
func TestPreflightMemoryWarning(t *testing.T){
 r:=testReq(0,1);r.Files[1].Content=strings.Replace(r.Files[1].Content,"%maxcore 3000","%maxcore 5000",1)
 got:=preflight(r);if !got.OK||len(got.Warnings)==0{t.Fatalf("missing warning: %+v",got)}
}

func TestPreflightM062XDispersion(t *testing.T) {
 for _,tc:=range []struct{method string; ok bool}{
  {"M062X D4",false},
  {"M06-2X d4",false},
  {"M062X DEFGRID3",true},
  {"M062X D3ZERO DEFGRID3",true},
  {"PBE0 D4",true},
  {"M062X DEFGRID3 # D4 is not active",true},
 } {
  req:=testReq(0,1)
  if strings.Contains(tc.method,"#") {
   req.Files[1].Content=strings.Replace(req.Files[1].Content,"PBE0 def2-SVP Opt","def2-SVP Opt "+tc.method,1)
  }else{
   req.Files[1].Content=strings.Replace(req.Files[1].Content,"PBE0",tc.method,1)
  }
  got:=preflight(req)
  if got.OK!=tc.ok{t.Fatalf("%s: %+v",tc.method,got)}
  if !tc.ok&&!strings.Contains(strings.Join(got.Errors," "),"D4"){t.Fatalf("missing dispersion diagnosis: %+v",got)}
 }
}

func TestPreflightTDMetaGradient(t *testing.T){
 const td="\n%tddft\n NRoots 5\n IRoot 1\nend\n"
 const lib="\n%method\n Method DFT\n Exchange hyb_mgga_x_m06_2x\n Correlation mgga_c_m06_2x\nend\n"
 for _,tc:=range []struct{name,method,blocks string;ok bool}{
  {"native-root","M062X Opt DEFGRID3",td,false},
  {"alias-root","M06-2X TightOpt DEFGRID3",td,false},
  {"native-tpssh","TPSSh Opt",td,false},
  {"composite-root","r2SCAN-3c Opt",td,false},
  {"libxc-root","Opt DEFGRID3",lib+td,true},
  {"libxc-dispersion","Opt DEFGRID3 D3ZERO",lib+td,false},
  {"normal-uks","UKS M062X Opt DEFGRID3","",true},
  {"vertical","M062X DEFGRID3",td,true},
  {"gga-root","PBE0 Opt",td,true},
  {"comment-only","M062X Opt DEFGRID3","\n# %tddft\n",true},
 }{
  t.Run(tc.name,func(t *testing.T){
   req:=testReq(0,1)
   req.Files[1].Content="! "+tc.method+" def2-SVP\n"+tc.blocks+"* xyzfile 0 1 water.xyz\n"
   got:=preflight(req)
   if got.OK!=tc.ok{t.Fatalf("%+v",got)}
   if !tc.ok&&!strings.Contains(strings.Join(got.Errors," "),"TD-DFT"){t.Fatalf("missing TD-DFT diagnosis: %+v",got)}
  })
 }
}

func TestPreflightLargeGBW(t *testing.T) {
 req:=testReq(0,3)
 req.Files[1].Content=strings.Replace(req.Files[1].Content,"Opt\n","Opt MOREAD\n%moinp \"seed.gbw\"\n",1)
 req.Files=append(req.Files,JobFile{Name:"seed.gbw",Data:make([]byte,16582288)})
 if got:=preflight(req);!got.OK{t.Fatalf("large GBW rejected: %+v",got)}
 req.Files[2].Data=make([]byte,(32<<20)+1)
 if preflight(req).OK{t.Fatal("oversize reference accepted")}
 if jobFileSizeLimit(".xyz")!=4<<20||jobFileSizeLimit(".inp")!=4<<20{t.Fatal("text input size limit changed")}
}
