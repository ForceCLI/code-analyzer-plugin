global class Handlers implements InstallHandler {
    global void onInstall(InstallContext context) {}

    global class Uninstall implements System.UninstallHandler {
        global void onUninstall(UninstallContext context) {}
    }

    public class PublicHandler implements InstallHandler {
        public void onInstall(InstallContext context) {}
    }

    global class Both implements UninstallHandler, InstallHandler {
        global void onInstall(InstallContext context) {}
        global void onUninstall(UninstallContext context) {}
    }
}
