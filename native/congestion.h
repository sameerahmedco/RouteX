#pragma once
// Advisory only. The same fixed ICMP target is sampled during quiet and busy
// periods. No claim about cause, maximum capacity, or guaranteed improvement.
struct CongestionHint {
 unsigned long long last=0,quietAt=0,generation=0;
 double baseline=-1,quiet[3]={};int quietN=0,busyN=0;
 bool elevated=false;
 void reset(){last=quietAt=0;baseline=-1;quietN=busyN=0;elevated=false;}
 void sample(unsigned long long now,unsigned long long gen,double ping,double down,double up){
  if(gen!=generation||!last||now<=last||now-last>20000){reset();generation=gen;}
  last=now;
  if(quietAt&&now-quietAt>300000){quietAt=0;quietN=busyN=0;baseline=-1;elevated=false;}
  if(ping<0||ping>60000||down<0||up<0){quietN=0;busyN=0;elevated=false;return;}
  if(down<=.25&&up<=.25){
   quiet[quietN%3]=ping;quietN=quietN<3?quietN+1:3;
   // Keep the most recent three quiet replies; use median, not the minimum.
   if(quietN==3){double a=quiet[0],b=quiet[1],c=quiet[2];baseline=a>b?(b>c?b:a>c?c:a):(a>c?a:b>c?c:b);quiet[0]=quiet[1];quiet[1]=quiet[2];quietAt=now;quietN=2;}
   busyN=0;elevated=false;return;
  }
  quietN=0;
  if((down>=1||up>=1)&&baseline>=0&&quietAt&&ping>=baseline+((baseline*.5>20)?baseline*.5:20)){
   if(busyN<3)busyN++;
  }else busyN=0;
  elevated=busyN>=3;
 }
 bool fresh(unsigned long long now)const{return last&&now>=last&&now-last<=20000;}
};
