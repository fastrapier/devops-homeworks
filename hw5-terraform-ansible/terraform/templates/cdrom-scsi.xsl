<?xml version="1.0"?>
<!-- Переносит CD-ROM (cloud-init ISO) с шины IDE на SCSI: у машины virt (aarch64) нет IDE.
     SCSI-контроллер (virtio-scsi) libvirt добавит сам. -->
<xsl:stylesheet version="1.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform">
  <xsl:output omit-xml-declaration="yes" indent="yes"/>

  <xsl:template match="node()|@*">
    <xsl:copy>
      <xsl:apply-templates select="node()|@*"/>
    </xsl:copy>
  </xsl:template>

  <xsl:template match="/domain/devices/disk[@device='cdrom']/target/@bus">
    <xsl:attribute name="bus">scsi</xsl:attribute>
  </xsl:template>

  <xsl:template match="/domain/devices/disk[@device='cdrom']/target/@dev">
    <xsl:attribute name="dev">sda</xsl:attribute>
  </xsl:template>
</xsl:stylesheet>
