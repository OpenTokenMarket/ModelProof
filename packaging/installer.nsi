; ModelProof installer: per-user, no administrator rights needed.
Unicode true
!include "MUI2.nsh"

!define APP "ModelProof"
!define DISPLAY "ModelProof 模型验真"
!ifndef VERSION
  !define VERSION "0.0.1"
!endif
Name "${DISPLAY}"
OutFile "..\dist\ModelProof-Setup-${VERSION}.exe"
InstallDir "$LOCALAPPDATA\Programs\${APP}"
InstallDirRegKey HKCU "Software\${APP}" "InstallDir"
RequestExecutionLevel user
SetCompressor /SOLID lzma
BrandingText "${DISPLAY} ${VERSION} · OpenTokenMarket"
VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${DISPLAY}"
VIAddVersionKey "FileDescription" "${DISPLAY} 安装程序"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "OpenTokenMarket"

!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\ModelProof.exe"
!define MUI_FINISHPAGE_RUN_TEXT "打开 ${DISPLAY}"
!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

Section "Install"
  ; a running copy would lock the files
  nsExec::Exec 'taskkill /IM ModelProof.exe /F'
  SetOutPath "$INSTDIR"
  File "..\dist\win\ModelProof.exe"
  File "..\dist\win\modelproof-cli.exe"
  File "..\dist\win\README.md"
  File "icon.ico"
  WriteUninstaller "$INSTDIR\Uninstall.exe"
  ; shortcuts of 1.0.x had the short name
  Delete "$SMPROGRAMS\${APP}\${APP}.lnk"
  Delete "$SMPROGRAMS\${APP}\卸载 ${APP}.lnk"
  Delete "$DESKTOP\${APP}.lnk"
  CreateDirectory "$SMPROGRAMS\${APP}"
  CreateShortcut "$SMPROGRAMS\${APP}\${DISPLAY}.lnk" "$INSTDIR\ModelProof.exe" "" "$INSTDIR\icon.ico"
  CreateShortcut "$SMPROGRAMS\${APP}\卸载 ${DISPLAY}.lnk" "$INSTDIR\Uninstall.exe"
  CreateShortcut "$DESKTOP\${DISPLAY}.lnk" "$INSTDIR\ModelProof.exe" "" "$INSTDIR\icon.ico"
  WriteRegStr HKCU "Software\${APP}" "InstallDir" "$INSTDIR"
  !define UNINST "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP}"
  WriteRegStr HKCU "${UNINST}" "DisplayName" "${DISPLAY}"
  WriteRegStr HKCU "${UNINST}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST}" "Publisher" "OpenTokenMarket"
  WriteRegStr HKCU "${UNINST}" "DisplayIcon" "$INSTDIR\icon.ico"
  WriteRegStr HKCU "${UNINST}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegDWORD HKCU "${UNINST}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  nsExec::Exec 'taskkill /IM ModelProof.exe /F'
  Delete "$INSTDIR\ModelProof.exe"
  Delete "$INSTDIR\modelproof-cli.exe"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\icon.ico"
  Delete "$INSTDIR\Uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${APP}\${DISPLAY}.lnk"
  Delete "$SMPROGRAMS\${APP}\卸载 ${DISPLAY}.lnk"
  Delete "$SMPROGRAMS\${APP}\${APP}.lnk"
  Delete "$SMPROGRAMS\${APP}\卸载 ${APP}.lnk"
  RMDir "$SMPROGRAMS\${APP}"
  Delete "$DESKTOP\${DISPLAY}.lnk"
  Delete "$DESKTOP\${APP}.lnk"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP}"
  DeleteRegKey HKCU "Software\${APP}"
  ; reports and settings in %LOCALAPPDATA%\ModelProof are the user's: kept
SectionEnd
