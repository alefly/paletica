using System.Windows;
using System.Windows.Controls;
using System.Text.Json.Nodes;
using PaleticaStudio.Core;
namespace PaleticaStudio.Views;

public partial class GitDialog : Window
{
    readonly GitExport? export;
    readonly bool persistPreferences;
    readonly string? sessionParent;
    GitPreferences preferences;
    GitPublication publication;
    GitContentSession? session;
    CancellationTokenSource? cancellation;
    bool ready,busy,closeAfter;
    (string Id,string Other,int Number,int OtherNumber,int Direction)? retrySwap;
    public GitDialog(GitExport? export,GitPreferences? testPreferences=null,string? sessionParent=null)
    {
        InitializeComponent();this.export=export;this.sessionParent=sessionParent;persistPreferences=testPreferences==null;
        preferences=testPreferences??GitPreferences.Load();publication=new(preferences,sessionParent);
        RemoteBox.Text=preferences.Remote;AuthorBox.Text=preferences.Author;EmailBox.Text=preferences.Email;
        if(export!=null)
        {
            var level=JsonNode.Parse(export.Manifest)!["levels"]![0]!;
            CurrentLevelInfo.Text=$"№{level["number"]!.GetValue<int>()} · {level["id"]!.GetValue<string>()}";
        }
        ready=true;Refresh();Loaded+=async(_,_)=>await LoadCatalogue();
        Closing+=(_,e)=>{if(busy){e.Cancel=true;closeAfter=true;cancellation?.Cancel();}};
    }
    void Refresh()
    {
        if(!ready)return;RemoteBox.IsEnabled=AuthorBox.IsEnabled=EmailBox.IsEnabled=ApplySettingsButton.IsEnabled=!busy;
        LoadButton.IsEnabled=!busy;AddButton.IsEnabled=export!=null&&!busy;
        var selected=LevelsList.SelectedItem as GitLevel;ArchiveButton.IsEnabled=selected?.Archived==false&&!busy;RestoreButton.IsEnabled=selected?.Archived==true&&!busy;
        int index=LevelsList.SelectedIndex;
        MoveUpButton.IsEnabled=!busy&&selected!=null&&(index>0||retrySwap is { Direction:-1 } pendingUp&&pendingUp.Id==selected.Id);
        MoveDownButton.IsEnabled=!busy&&selected!=null&&(index>=0&&index<LevelsList.Items.Count-1||retrySwap is { Direction:1 } pendingDown&&pendingDown.Id==selected.Id);
        LevelsList.IsEnabled=ShowArchivedBox.IsEnabled=!busy;CancelButton.Visibility=busy?Visibility.Visible:Visibility.Collapsed;
    }
    async Task Run(Func<CancellationToken,Task> operation)
    {
        if(busy)return;busy=true;cancellation=new();Progress.Value=.05;Progress.IsIndeterminate=true;Refresh();
        try{await operation(cancellation.Token);}
        catch(OperationCanceledException){StatusText.Text="Операция остановлена. Для продолжения нажмите ту же кнопку.";}
        catch(Exception ex)
        {
            StatusText.Text=ex.Message;if(ex.Message.Contains("не настроены имя"))Advanced.IsExpanded=true;
            MessageBox.Show(this,ex.Message,"Paletica · Уровни",MessageBoxButton.OK,MessageBoxImage.Warning);
        }
        finally
        {
            session=publication.Session;busy=false;cancellation.Dispose();cancellation=null;Progress.IsIndeterminate=false;Filter();Refresh();
            if(session!=null){DiffBox.Text=session.Diff.Length>0?session.Diff:"Изменений нет.";WorkingFolderBox.Text=session.Folder;}
            if(closeAfter){closeAfter=false;_ = Dispatcher.BeginInvoke(Close);}
        }
    }
    async Task LoadCatalogue()
    {
        await Run(async token=>
        {
            retrySwap=null;StatusText.Text="Загружаем уровни…";session=await publication.Load(token);Filter();if(LevelsList.Items.Count>0)LevelsList.SelectedIndex=0;Progress.Value=1;
            StatusText.Text="Готово. Публикация, архивирование и восстановление выполняются одной кнопкой.";
        });
    }
    async void Load_Click(object sender,RoutedEventArgs e)=>await LoadCatalogue();
    void Filter()
    {
        string? selected=(LevelsList.SelectedItem as GitLevel)?.Id;
        LevelsList.ItemsSource=session?.Levels.Where(l=>ShowArchivedBox.IsChecked==true||!l.Archived).ToList();
        LevelsList.SelectedItem=session?.Levels.FirstOrDefault(l=>l.Id==selected&&(ShowArchivedBox.IsChecked==true||!l.Archived));
        if(session!=null)CatalogueInfo.Text=$"Активных: {session.Levels.Count(l=>!l.Archived)} · в архиве: {session.Levels.Count(l=>l.Archived)}";
    }
    void Filter_Changed(object sender,RoutedEventArgs e){if(ready)Filter();}
    void Level_Changed(object sender,SelectionChangedEventArgs e)
    {
        if(!ready)return;Refresh();PreviewImage.Source=null;ColourSamples.ItemsSource=null;
        if(session==null||LevelsList.SelectedItem is not GitLevel level)return;
        try
        {
            PreviewImage.Source=GitPreview.Render(session,level,700);
            var colours=(JsonArray)session.LevelData(level.Id)["colors"]!;
            ColourSamples.ItemsSource=colours.Select(c=>c!["target"]!.GetValue<string>()).ToArray();
        }
        catch(Exception ex){StatusText.Text="Не удалось показать превью. Подробности — в дополнительных настройках.";DiffBox.Text=ex.ToString();}
    }
    async void MoveUp_Click(object sender,RoutedEventArgs e)=>await Move(-1);
    async void MoveDown_Click(object sender,RoutedEventArgs e)=>await Move(1);
    async Task Move(int direction)
    {
        if(busy||LevelsList.SelectedItem is not GitLevel selected)return;
        var pending=retrySwap;
        if(pending==null||pending.Value.Id!=selected.Id||pending.Value.Direction!=direction)
        {
            int target=LevelsList.SelectedIndex+direction;if(target<0||target>=LevelsList.Items.Count)return;
            var other=(GitLevel)LevelsList.Items[target];pending=(selected.Id,other.Id,selected.Number,other.Number,direction);
        }
        retrySwap=pending;var swap=pending.Value;
        await Run(async token=>
        {
            var result=await publication.Reorder(swap.Id,swap.Other,swap.Number,swap.OtherNumber,token,PublicationProgress());
            session=publication.Session;retrySwap=null;StatusText.Text=result.Message;Progress.Value=1;
        });
    }
    IProgress<(double,string)> PublicationProgress()=>new Progress<(double,string)>(v=>{Progress.IsIndeterminate=false;Progress.Value=v.Item1;StatusText.Text=v.Item2;});
    async void Add_Click(object sender,RoutedEventArgs e)
    {
        if(export==null)return;await Run(async token=>
        {
            var result=await publication.Publish(export,token,PublicationProgress());session=publication.Session;StatusText.Text=result.Message;Progress.Value=1;
        });
    }
    async void Archive_Click(object sender,RoutedEventArgs e)=>await Archive(true);
    async void Restore_Click(object sender,RoutedEventArgs e)=>await Archive(false);
    async Task Archive(bool archive)
    {
        if(LevelsList.SelectedItem is not GitLevel selected)return;await Run(async token=>
        {
            var result=await publication.Archive(selected.Id,archive,token,PublicationProgress());session=publication.Session;StatusText.Text=result.Message;Progress.Value=1;
        });
    }
    async void ApplySettings_Click(object sender,RoutedEventArgs e)
    {
        if(busy)return;
        try
        {
            var changed=new GitPreferences{Remote=RemoteBox.Text.Trim(),Author=AuthorBox.Text.Trim(),Email=EmailBox.Text.Trim()};
            _=new GitContentSession(changed.Remote,Path.Combine(GitPreferences.AppFolder,"GitSessions"));
            if(persistPreferences)changed.Save();preferences=changed;publication=new(preferences,sessionParent);session=null;await LoadCatalogue();
        }
        catch(Exception ex){StatusText.Text=ex.Message;MessageBox.Show(this,ex.Message,"Настройки",MessageBoxButton.OK,MessageBoxImage.Warning);}
    }
    void Cancel_Click(object sender,RoutedEventArgs e)=>cancellation?.Cancel();
}
