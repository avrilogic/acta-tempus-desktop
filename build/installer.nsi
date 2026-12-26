; Installer fuer ActaTempus Desktop. Gebaut von scripts/build.sh:
;
;   makensis -INPUTCHARSET UTF8 -DVERSION=1.2.3 -DVERSION4=1.2.3.0 \
;            -DEXE=/pfad/ActaTempusDVR.exe -DOUTFILE=/pfad/ActaTempusDesktop-Setup-1.2.3.exe installer.nsi
;
; Installiert pro Benutzer nach %LOCALAPPDATA%\Programs\ActaTempus Desktop, ohne
; Adminrechte. Das Programm legt config.yaml, den Ordner screenshots\ und das
; Profil der Oberflaeche (webview\) neben die exe, in einen Ordner, der fuer
; den Benutzer beschreibbar ist.
;
; Bis Version 1 hiess das Programm ScreenDVR, in 2.0 ActaTempus DVR. Die
; Registry-Schluessel heissen weiter wie am Anfang (REGID): Damit findet ein
; Update die alte Installation und bleibt in ihrem Ordner, wo die Aufnahmen
; liegen, und unter "Apps" steht kein zweiter Eintrag. Auch die exe behaelt ihren
; Namen aus 2.0; an ihrem Pfad haengen Autostart, angeheftete Symbole und
; Firewall-Regeln.

Unicode true
SetCompressor /SOLID lzma

!include "MUI2.nsh"
!include "LogicLib.nsh"

!define APP      "ActaTempus Desktop"
!define EXENAME  "ActaTempusDVR.exe"
!define REGID    "ScreenDVR"
!define RUNKEY   "Software\Microsoft\Windows\CurrentVersion\Run"
; Name und Inhalt wie internal/desktop (autostartID, AutostartFlag), damit der
; Schalter in den Einstellungen denselben Eintrag sieht.
!define RUNNAME  "ActaTempusDVR"
!define MUTEX    "Local\ScreenDVR_SingleInstance_v1"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${REGID}"

Name "${APP}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\${APP}"
InstallDirRegKey HKCU "Software\${REGID}" "InstallDir"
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

; Laeuft das Programm noch, laesst sich die exe nicht ersetzen. Dieselbe Mutex,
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

; Die Verknuepfungen eines frueheren Namens bekommen den neuen.
!macro TakeOver NAME
  Delete "$SMPROGRAMS\${NAME}.lnk"
  ${If} ${FileExists} "$DESKTOP\${NAME}.lnk"
    Delete "$DESKTOP\${NAME}.lnk"
    CreateShortCut "$DESKTOP\${APP}.lnk" "$INSTDIR\${EXENAME}"
  ${EndIf}
  ${If} ${FileExists} "$SMSTARTUP\${NAME}.lnk"
    Delete "$SMSTARTUP\${NAME}.lnk"
    WriteRegStr HKCU "${RUNKEY}" "${RUNNAME}" '"$INSTDIR\${EXENAME}" --autostart'
  ${EndIf}
!macroend

Section "${APP}" SecApp
  SectionIn RO
  SetOutPath "$INSTDIR"
  File "/oname=${EXENAME}" "${EXE}"
  WriteUninstaller "$INSTDIR\Uninstall.exe"

  CreateShortCut "$SMPROGRAMS\${APP}.lnk" "$INSTDIR\${EXENAME}"

  Delete "$INSTDIR\ScreenDVR.exe"
  !insertmacro TakeOver "ScreenDVR"
  !insertmacro TakeOver "ActaTempus DVR"

  WriteRegStr HKCU "Software\${REGID}" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayName" "${APP}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\${EXENAME}"
  WriteRegStr HKCU "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINSTKEY}" "UninstallString" '"$INSTDIR\Uninstall.exe"'
  WriteRegStr HKCU "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\Uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "NoRepair" 1
  WriteRegDWORD HKCU "${UNINSTKEY}" "EstimatedSize" 26000
SectionEnd

Section /o "Verknüpfung auf dem Desktop" SecDesktop
  SetOutPath "$INSTDIR"
  CreateShortCut "$DESKTOP\${APP}.lnk" "$INSTDIR\${EXENAME}"
SectionEnd

Section /o "Mit Windows starten" SecAutostart
  WriteRegStr HKCU "${RUNKEY}" "${RUNNAME}" '"$INSTDIR\${EXENAME}" --autostart'
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecApp}       "Das Programm und ein Eintrag im Startmenü."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop}   "Eine Verknüpfung auf dem Desktop."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecAutostart} "Startet ${APP} bei jeder Anmeldung im Infobereich, ohne Fenster."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

Section "Uninstall"
  Delete "$INSTDIR\${EXENAME}"
  Delete "$INSTDIR\Uninstall.exe"
  Delete "$SMPROGRAMS\${APP}.lnk"
  Delete "$DESKTOP\${APP}.lnk"
  DeleteRegValue HKCU "${RUNKEY}" "${RUNNAME}"
  DeleteRegKey HKCU "${UNINSTKEY}"
  DeleteRegKey HKCU "Software\${REGID}"

  RMDir /r "$INSTDIR\webview"
  ; Der API-Schluessel fuer ActaTempus (internal/secret) bleibt nicht zurueck.
  nsExec::Exec 'cmdkey /delete:ActaTempusDVR/api-key'
  Pop $0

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
