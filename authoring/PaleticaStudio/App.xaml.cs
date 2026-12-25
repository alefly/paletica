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
        var window=new MainWindow();MainWindow=window;window.Show();
        if(e.Args.Length>0&&File.Exists(e.Args[0]))
        {
            if(Path.GetExtension(e.Args[0]).Equals(".paletica-project",StringComparison.OrdinalIgnoreCase))await window.LoadProjectAsync(e.Args[0]);else await window.LoadImageAsync(e.Args[0]);
        }
    }
}
