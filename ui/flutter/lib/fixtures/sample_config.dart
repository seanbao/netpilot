const sampleConfig = '''
mixed-port: 7890
allow-lan: false
mode: rule
log-level: info

proxies:
  - name: demo-ss-1
    type: ss
    server: example-ss.invalid
    port: 8388
    cipher: aes-128-gcm
    password: fake-password
  - name: demo-vmess-1
    type: vmess
    server: example-vmess.invalid
    port: 443
    uuid: 00000000-0000-4000-8000-000000000000
    alterId: 0
    cipher: auto
    tls: true

proxy-groups:
  - name: AUTO
    type: url-test
    proxies:
      - demo-ss-1
      - demo-vmess-1
    url: https://www.gstatic.com/generate_204
    interval: 300

rules:
  - DOMAIN-SUFFIX,example.invalid,AUTO
  - MATCH,AUTO
''';
