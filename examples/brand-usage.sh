#!/bin/bash
# Router LFExp 品牌配置示例

# 示例 1：路飞 Cloud 品牌登录
echo "=== 示例 1：使用路飞Cloud品牌配置登录 ==="
export LFEXP_CONFIG_KEY="your-lufei-config-key-here"

echo "your-password" | lfrouterd \
  --brand-config=/opt/router-lfexp/config/brand.lufei.json \
  --login-email=user@example.com

# 示例 2：米兔 Cloud 品牌（不同数据目录）
echo "=== 示例 2：使用米兔Cloud品牌配置 ==="
export LFEXP_CONFIG_KEY="your-mitu-config-key-here"

lfrouterd \
  --brand-config=/opt/router-lfexp/config/brand.mitu.json \
  --apply-saved \
  --outbound-mode=split \
  --web-ui \
  --web-port=9091

# 示例 3：查看品牌数据目录
echo "=== 品牌数据目录 ==="
echo "路飞Cloud: ~/.local/share/lufei.app/"
echo "米兔Cloud: ~/.local/share/mitu.app/"
ls -la ~/.local/share/*.app/ 2>/dev/null || echo "尚未创建品牌目录"

# 示例 4：验证远程配置获取
echo "=== 测试远程配置获取 ==="
# 临时测试（不实际登录）
cat > /tmp/test-brand.json << 'EOF'
{
  "id": "test",
  "name_zh": "测试",
  "name_en": "Test",
  "remote_config_urls": [
    "https://oss1.example.com/config.enc",
    "https://oss2.example.com/config.enc"
  ]
}
EOF

# 注意：实际使用时需要配置正确的 OSS URL 和解密密钥
echo "配置文件示例已创建：/tmp/test-brand.json"
