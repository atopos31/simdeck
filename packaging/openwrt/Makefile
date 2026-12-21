include $(TOPDIR)/rules.mk

PKG_NAME:=simdeck
PKG_VERSION:=0.1.0
PKG_RELEASE:=1

PKG_MAINTAINER:=atopos31
PKG_LICENSE:=GPL-3.0-or-later AND LGPL-2.1-or-later

include $(INCLUDE_DIR)/package.mk

define Package/simdeck
  SECTION:=net
  CATEGORY:=Network
  TITLE:=SimDeck pure-Go eSIM (SGP.22) & Starlink-style cellular dashboard
  URL:=https://github.com/atopos31/simdeck
  DEPENDS:=+ca-bundle
endef

define Package/simdeck/description
  Standalone pure-Go SGP.22 eSIM manager and live cellular link telemetry
  dashboard for ZTE F50 / MU300 / U30 Air / V50 OpenWrt (mu300-linux) devices.
  Zero external lpac, libcurl, or socat dependencies.
endef

define Package/simdeck/conffiles
/etc/config/simdeck
endef

define Build/Compile
	true
endef

define Package/simdeck/install
	$(INSTALL_DIR) $(1)/usr/bin
	$(INSTALL_BIN) $(CURDIR)/../../dist/simdeck-linux-arm64 $(1)/usr/bin/simdeck
	$(INSTALL_DIR) $(1)/etc/init.d
	$(INSTALL_BIN) ./files/simdeck.init $(1)/etc/init.d/simdeck
	$(INSTALL_DIR) $(1)/etc/config
	$(INSTALL_CONF) ./files/simdeck.config $(1)/etc/config/simdeck
	$(INSTALL_DIR) $(1)/usr/share/luci/menu.d
	$(INSTALL_DATA) ./files/luci-app-simdeck.json $(1)/usr/share/luci/menu.d/luci-app-simdeck.json
	$(INSTALL_DIR) $(1)/www/luci-static/resources/view/simdeck
	$(INSTALL_DATA) ./files/luci-simdeck-view.js $(1)/www/luci-static/resources/view/simdeck/index.js
endef

$(eval $(call BuildPackage,simdeck))
