; Installer fuer ScreenDVR. Gebaut von scripts/build.sh:
;
;   makensis -INPUTCHARSET UTF8 -DVERSION=1.2.3 -DVERSION4=1.2.3.0 \
;            -DEXE=/pfad/ScreenDVR.exe -DOUTFILE=/pfad/ScreenDVR-Setup-1.2.3.exe installer.nsi
;
; Installiert pro Benutzer nach %LOCALAPPDATA%\Programs\ScreenDVR, ohne
; Adminrechte. ScreenDVR legt config.yaml und den Ordner screenshots\ im
; Arbeitsverzeichnis an; alle Verknuepfungen starten deshalb im
; Installationsordner, der fuer den Benutzer beschreibbar ist.

Unicode true
SetCompressor /SOLID lzma

!include "MUI2.nsh"
!include "LogicLib.nsh"

!define APP      "ScreenDVR"
!define EXENAME  "ScreenDVR.exe"
!define MUTEX    "Local\ScreenDVR_SingleInstance_v1"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APP}"

Name "${APP}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\${APP}"
InstallDirRegKey HKCU "Software\${APP}" "InstallDir"
RequestExecutionLevel user
ShowInstDetails nevershow
ShowUninstDetails nevershow

VIProductVersion "${VERSION4}"
VIAddVersionKey /LANG=1031 "ProductName" "${APP}"
VIAddVersionKey /LANG=1031 "FileDescription" "${APP} Setup"
VIAddVersionKey /LANG=1031 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=1031 "FileVersion" "${VERSION}"

!define MUI_ICON   "../assets/app.ico"
!define MUI_UNICON "../assets/app.ico"
!define MUI_ABORTWARNING
!define MUI_COMPONENTSPAGE_SMALLDESC
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "${APP} jetzt starten"
!define MUI_FINISHPAGE_RUN_FUNCTION StartApp

!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "German"

; Laeuft ScreenDVR noch, laesst sich die exe nicht ersetzen. Dieselbe Mutex,
; mit der sich die App gegen einen zweiten Start sperrt, zeigt das an.
!macro WaitForAppExit un
Function ${un}WaitForAppExit
  loop:
    System::Call 'kernel32::OpenMutexW(i 0x00100000, i 0, w "${MUTEX}") p .r0'
    ${If} $0 P<> 0
      System::Call 'kernel32::CloseHandle(p r0)'
      IfSilent abort
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION \
        "${APP} läuft noch.$\n$\nBitte im Infobereich der Taskleiste über das Menü von ${APP} „Beenden“ wählen und dann „Wiederholen“ klicken." \
        IDRETRY loop
      abort:
      Abort
    ${EndIf}
FunctionEnd
!macroend
!insertmacro WaitForAppExit ""
!insertmacro WaitForAppExit "un."

Function .onInit
  Call WaitForAppExit
FunctionEnd

Function un.onInit
  Call un.WaitForAppExit
FunctionEnd

Function StartApp
  ; Exec startet im $OUTDIR, also im Installationsordner.
  SetOutPath "$INSTDIR"
  Exec '"$INSTDIR\${EXENAME}"'
FunctionEnd

Section "${APP}" SecApp
  SectionIn RO
  SetOutPath "$INSTDIR"
  File "/oname=${EXENAME}" "${EXE}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateShortCut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${EXENAME}"

  WriteRegStr HKCU "Software\${APP}" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\${EXENAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "EstimatedSize" 15000
SectionEnd

Section /o "Verknüpfung auf dem Desktop" SecDesktop
  SetOutPath "$INSTDIR"
  CreateShortCut "$DESKTOP\${APP}.lnk" "$INSTDIR\${EXENAME}"
SectionEnd

Section /o "Mit Windows starten" SecAutostart
  SetOutPath "$INSTDIR"
  CreateShortCut "$SMSTARTUP\${APP}.lnk" "$INSTDIR\${EXENAME}"
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecApp}       "Das Programm und ein Eintrag im Startmenü."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop}   "Eine Verknüpfung auf dem Desktop."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecAutostart} "Startet ${APP} bei jeder Anmeldung (Verknüpfung im Autostart-Ordner)."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  Delete "$INSTDIR\${EXENAME}"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$DESKTOP\${APP}.lnk"
  Delete "$SMSTARTUP\${APP}.lnk"
  DeleteRegKey HKCU "${UNINSTKEY}"
  DeleteRegKey HKCU "Software\${APP}"

  ; Aufnahmen und Einstellungen bleiben, ausser der Benutzer will es anders.
  ; Still (/S) wird nie etwas davon geloescht.
  IfSilent keep
  ${If} ${FileExists} "$INSTDIR\screenshots\*.*"
  ${OrIf} ${FileExists} "$INSTDIR\config.yaml"
    MessageBox MB_YESNO|MB_DEFBUTTON2|MB_ICONQUESTION \
      "Auch die Aufnahmen (Ordner screenshots) und die Einstellungen (config.yaml) in$\n$INSTDIR$\nlöschen?$\n$\nOhne Löschen bleiben sie für eine spätere Installation erhalten." \
      IDNO keep
    RMDir /r "$INSTDIR\screenshots"
    Delete "$INSTDIR\config.yaml"
  ${EndIf}
  keep:
  RMDir "$INSTDIR"
SectionEnd
