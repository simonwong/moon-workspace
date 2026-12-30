# 装和发布都要的签名准备，由 install.sh 和 release.sh 读进去，不单独跑。
# 有描述文件：设好 MOON_PROFILE、team，生成 build/keychain.entitlements。没有就什么都不设。
# id 是开发证书，没有是空的。
unset MOON_PROFILE
profile=signing/moon.provisionprofile
if [[ -f $profile ]]; then
  # 描述文件过期后系统不让应用打开，所以剩不到 30 天就先停下
  until=$(security cms -D -i $profile | plutil -extract ExpirationDate raw -)
  if (( $(date -juf "%Y-%m-%dT%H:%M:%SZ" "$until" +%s) - $(date +%s) < 30 * 86400 )); then
    echo "描述文件 $until 到期，先运行 scripts/profile.sh 换一份。" >&2
    exit 1
  fi
  export MOON_PROFILE=$profile
  # 钥匙串分组前面要带团队编号，从描述文件里读
  team=$(security cms -D -i $profile | plutil -extract TeamIdentifier.0 raw -)
  mkdir -p build
  sed "s/\$(AppIdentifierPrefix)/$team./" signing/keychain.entitlements > build/keychain.entitlements
fi
id=$(security find-identity -v -p codesigning | grep "Apple Development" | grep -v REVOKED | awk 'NR==1 {print $2}')
