#include <nss.h>
#include <resolv.h>
#include <arpa/inet.h>
#include <sys/time.h>
#include <unistd.h>
#include <stdint.h>
#include <string.h>
#include <errno.h>
#include <netdb.h>

// Only .netdock reaches the private resolver. Leave libc's resolver state untouched.
static int lookup(const char *name, unsigned char *addr) {
    unsigned char q[512], a[512];
    struct __res_state state = {0};
    if (res_ninit(&state)) return 0;
    int len=res_nmkquery(&state,QUERY,name,C_IN,T_A,NULL,0,NULL,q,sizeof q);
    res_nclose(&state);
    if(len<=0) return 0;
    int fd=socket(AF_INET,SOCK_DGRAM|SOCK_CLOEXEC,0);
    if(fd<0) return 0;
    struct sockaddr_in server={.sin_family=AF_INET,.sin_port=htons(53)};
    inet_pton(AF_INET,"127.77.53.53",&server.sin_addr);
    struct timeval tv={.tv_usec=500000};
    int n=-1;
    if(!setsockopt(fd,SOL_SOCKET,SO_RCVTIMEO,&tv,sizeof tv) &&
       !connect(fd,(struct sockaddr*)&server,sizeof server) && send(fd,q,len,0)==len)
       n=recv(fd,a,sizeof a,0);
    close(fd);
    ns_msg msg;
    ns_rr rr;
    if(n<12 || memcmp(q,a,2) || ns_initparse(a,n,&msg) ||
       !ns_msg_getflag(msg,ns_f_qr) || ns_msg_getflag(msg,ns_f_rcode) ||
       ns_parserr(&msg,ns_s_an,0,&rr) || ns_rr_type(rr)!=T_A ||
       ns_rr_class(rr)!=C_IN || ns_rr_rdlen(rr)!=4) return 0;
    memcpy(addr,ns_rr_rdata(rr),4);
    return 1;
}
enum nss_status _nss_netdock_gethostbyname2_r(const char *name,int af,struct hostent *h,
 char *buf,size_t size,int *err,int *herr){
    size_t len=strlen(name), end=len;
    if(end && name[end-1]=='.') end--;
    if(end<=8 || strncasecmp(name+end-8,".netdock",8)) return NSS_STATUS_UNAVAIL;
    size_t pad=(-(uintptr_t)buf)%sizeof(char*);
    if(size<pad+3*sizeof(char*)+4+len+1){
        *err=ERANGE; *herr=NETDB_INTERNAL; return NSS_STATUS_TRYAGAIN;
    }
    char **list=(char**)(buf+pad);
    unsigned char *ip=(unsigned char*)(list+3);
    if(af!=AF_INET || !lookup(name,ip)){
        *err=ENOENT; *herr=HOST_NOT_FOUND; return NSS_STATUS_NOTFOUND;
    }
    list[0]=(char*)ip; list[1]=list[2]=NULL;
    h->h_aliases=list+2; h->h_addr_list=list; h->h_length=4; h->h_addrtype=AF_INET;
    h->h_name=memcpy(ip+4,name,len+1);
    *err=*herr=0; return NSS_STATUS_SUCCESS;
}
enum nss_status _nss_netdock_gethostbyname_r(const char *name,struct hostent *h,
 char *buf,size_t size,int *err,int *herr){
    return _nss_netdock_gethostbyname2_r(name,AF_INET,h,buf,size,err,herr);
}
