# mDNS 广播旁车：容器用 host 网络，只负责把族谱服务广播到局域网
FROM alpine:3.20
RUN apk add --no-cache avahi avahi-tools dbus tini
COPY entrypoint.sh /usr/local/bin/entrypoint.sh
ENV ADVERTISE_NAME="族谱系统" ADVERTISE_PORT=8888 ADVERTISE_PATH=/ 
ENTRYPOINT ["/sbin/tini","--","/usr/local/bin/entrypoint.sh"]
