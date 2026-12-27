FROM docker.io/library/alpine:3.22
RUN ln -s /sbin/ip /usr/sbin/ip
COPY --chmod=0755 payload /usr/local/bin/netdock-gateway
ENV XDG_CONFIG_HOME=/data
ENTRYPOINT ["/usr/local/bin/netdock-gateway","gateway"]
