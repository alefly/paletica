using System.Windows;
namespace PaleticaStudio;
public partial class App : Application
{
    protected override async void OnStartup(StartupEventArgs e)
    {
        base.OnStartup(e);
        if(e.Args.Length>=2&&e.Args[0]=="--self-test")
        {
            try{await SelfTests.Run(e.Args[1],e.Args.Length>2?e.Args[2]:null);Shutdown(0);}
            catch(Exception ex){Directory.CreateDirectory(e.Args[1]);File.WriteAllText(Path.Combine(e.Args[1],"failure.txt"),ex.ToString());Shutdown(1);}return;
        }
        if(e.Args.Length==2&&e.Args[0]=="--git-preview"&&Directory.Exists(e.Args[1]))
        {
            string local=Path.GetFullPath(e.Args[1]);var dialog=new Views.GitDialog(null,new Core.GitPreferences{Remote=local,Author="Studio UI Test",Email="studio-ui@example.invalid"},Path.Combine(Path.GetDirectoryName(local)!,"ui-sessions"));MainWindow=dialog;dialog.Show();return;
        }
        var window=new MainWindow();MainWindow=window;window.Show();
        if(e.Args.Length>0&&File.Exists(e.Args[0]))
        {
            if(Path.GetExtension(e.Args[0]).Equals(".paletica-project",StringComparison.OrdinalIgnoreCase))await window.LoadProjectAsync(e.Args[0]);else await window.LoadImageAsync(e.Args[0]);
        }
    }
}
