#pragma once
// Passive, local-only sampling. Rates are physical interface traffic, not ISP capacity.
// Windows MIB_IF_ROW2 x64 layout (netioapi.h); explicit offsets checked at compile time.
struct RxGuid{DWORD a;WORD b,c;BYTE d[8];};
struct RxIfRow2{
 unsigned long long luid;DWORD index;RxGuid guid;wchar_t alias[257],description[257];
 DWORD addressLength;BYTE address[32],permanent[32];DWORD mtu,type,tunnel,media,physical,access,direction;
 BYTE flags;DWORD oper,admin,mediaState;RxGuid networkGuid;DWORD connection;
 unsigned long long txLink,rxLink,inOctets,inUnicast,inNonUnicast,inDiscards,inErrors,inUnknown,inUnicastOctets,inMulticastOctets,inBroadcastOctets,
 outOctets,outUnicast,outNonUnicast,outDiscards,outErrors,outUnicastOctets,outMulticastOctets,outBroadcastOctets,outQueue;
};
struct RxIfTable2{DWORD count;RxIfRow2 rows[1];};
static_assert(sizeof(RxIfRow2)==1352 && __builtin_offsetof(RxIfRow2,flags)==1152 && __builtin_offsetof(RxIfRow2,inOctets)==1208 && __builtin_offsetof(RxIfRow2,outOctets)==1280 && __builtin_offsetof(RxIfTable2,rows)==8,"Windows interface ABI mismatch");
struct TrafficCounter{unsigned long long id,rx,tx,rxErrors,txErrors,rxDrops,txDrops;};
struct TrafficMeter{
 static const int cap=128,historyCap=60;
 TrafficCounter prev[cap];int prevCount=0,count=0,n=0;unsigned long long previousAt=0,updated=0,generation=0;
 double rowDown[cap],rowUp[cap],rowErrors[cap],rowDrops[cap];
 double down=-1,up=-1,peakDown=-1,peakUp=-1,received=0,sent=0,downHistory[historyCap],upHistory[historyCap];
 bool enabled=true;const char* detail="Waiting for the first adapter reading";
 void gap(const char* why){down=up=-1;detail=why;append(-1,-1);}
 void append(double d,double u){if(n==historyCap){for(int i=1;i<n;i++){downHistory[i-1]=downHistory[i];upHistory[i-1]=upHistory[i];}n--;}downHistory[n]=d;upHistory[n++]=u;}
 void resetBaseline(){generation++;prevCount=0;previousAt=0;updated=0;count=0;down=up=-1;}
 double adapterDown(int i) const{return down>=0&&i>=0&&i<count?rowDown[i]:-1;}
 double adapterUp(int i) const{return up>=0&&i>=0&&i<count?rowUp[i]:-1;}
 double adapterErrors(int i) const{return down>=0&&i>=0&&i<count?rowErrors[i]:-1;}
 double adapterDrops(int i) const{return down>=0&&i>=0&&i<count?rowDrops[i]:-1;}
 void toggle(){enabled=!enabled;resetBaseline();gap(enabled?"Resuming; waiting for adapter readings":"Live traffic paused");}
 void clear(){n=0;received=sent=0;peakDown=peakUp=-1;resetBaseline();detail=enabled?"Session reset; waiting for readings":"Live traffic paused";}
 void unavailable(const char* why){resetBaseline();gap(why);}
 void baseline(const TrafficCounter* rows,int len,unsigned long long now){for(int i=0;i<len;i++)prev[i]=rows[i];prevCount=count=len;previousAt=now;updated=now;}
 void sample(const TrafficCounter* rows,int len,unsigned long long now){
  if(!enabled)return;
  if(len<=0||len>cap){unavailable(len<=0?"No active physical network adapter":"Too many network adapters to sample");return;}
  for(int i=0;i<len;i++)for(int j=0;j<i;j++)if(rows[i].id==rows[j].id){unavailable("Duplicate interface identifiers; retrying");return;}
  if(!previousAt||now<=previousAt||now-previousAt>10000||prevCount!=len){generation++;baseline(rows,len,now);gap("Establishing a fresh adapter baseline");return;}
  double rx=0,tx=0;bool valid=true;
  for(int i=0;i<len;i++){int j=0;for(;j<prevCount;j++)if(rows[i].id==prev[j].id)break;if(j==prevCount||rows[i].rx<prev[j].rx||rows[i].tx<prev[j].tx){valid=false;break;}rx+=(double)(rows[i].rx-prev[j].rx);tx+=(double)(rows[i].tx-prev[j].tx);}
  double elapsed=(double)(now-previousAt);
  // Row rates follow the current sample order, not the Windows enumeration order
  // of the previous sample. No rates are exposed when the aggregate is invalid.
  if(valid)for(int i=0;i<len;i++){int j=0;while(rows[i].id!=prev[j].id)j++;rowDown[i]=(double)(rows[i].rx-prev[j].rx)*8.0/(elapsed*1000.0);rowUp[i]=(double)(rows[i].tx-prev[j].tx)*8.0/(elapsed*1000.0);
   const TrafficCounter&a=rows[i],&b=prev[j];
   rowErrors[i]=a.rxErrors>=b.rxErrors&&a.txErrors>=b.txErrors?(double)(a.rxErrors-b.rxErrors)+(double)(a.txErrors-b.txErrors):-1;
   rowDrops[i]=a.rxDrops>=b.rxDrops&&a.txDrops>=b.txDrops?(double)(a.rxDrops-b.rxDrops)+(double)(a.txDrops-b.txDrops):-1;
  }
  baseline(rows,len,now);
  if(!valid){generation++;gap("Network adapter changed or counter reset; retrying");return;}
  down=rx*8.0/(elapsed*1000.0);up=tx*8.0/(elapsed*1000.0);received+=rx;sent+=tx;
  if(down>peakDown)peakDown=down;if(up>peakUp)peakUp=up;append(down,up);detail="Live physical adapter traffic";
 }
};
static bool physicalTrafficRow(const RxIfRow2 &r){return r.oper==1 && (r.flags&1)!=0 && !(r.flags&(2|16|32|128)) && r.tunnel==0 && r.type!=24 && r.type!=131;}
