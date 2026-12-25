using System.Windows;
using System.Windows.Controls;
using System.Windows.Media;
using System.Text.Json.Nodes;
using PaleticaStudio.Core;
namespace PaleticaStudio.Views;

public partial class GitDialog : Window
{
    sealed class Preferences
    {
        public string Remote { get; set; }="https://github.com/alefly/paletica.git";
        public string Author { get; set; }="";
        public string Email { get; set; }="";
    }
    readonly GitExport? export;
    readonly string appData=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"PaleticaStudio");
    GitContentSession? session;
    CancellationTokenSource? cancellation;
    bool ready,busy,published,closeAfter;
    public GitDialog(GitExport? export)
    {
        InitializeComponent();this.export=export;
        try
        {
            var path=Path.Combine(appData,"git-settings.json");if(File.Exists(path)&&new FileInfo(path).Length<1024*1024)
            {var p=JsonSerializer.Deserialize<Preferences>(File.ReadAllBytes(path),Storage.Json);if(p!=null){RemoteBox.Text=p.Remote;AuthorBox.Text=p.Author;EmailBox.Text=p.Email;}}
        }
        catch{}
        ready=true;Refresh();Closing+=(_,e)=>{if(busy){e.Cancel=true;closeAfter=true;cancellation?.Cancel();}};
    }
    void SavePreferences()
    {
        try{Directory.CreateDirectory(appData);File.WriteAllBytes(Path.Combine(appData,"git-settings.json"),JsonSerializer.SerializeToUtf8Bytes(new Preferences{Remote=RemoteBox.Text,Author=AuthorBox.Text,Email=EmailBox.Text},Storage.Json));}catch{}
    }
    void Refresh()
    {
        if(!ready)return;bool pending=session?.Prepared==true&&!published;
        RemoteBox.IsEnabled=!busy;LoadButton.IsEnabled=!busy;LoadButton.Content=session==null?"Загрузить каталог":"Обновить сеанс";
        AddButton.IsEnabled=export!=null&&session!=null&&!busy&&!pending&&!published;GitNumberBox.IsEnabled=GitIdBox.IsEnabled=AddButton.IsEnabled;
        var selected=LevelsList.SelectedItem as GitLevel;ArchiveButton.IsEnabled=selected?.Archived==false&&!busy&&!pending&&!published;RestoreButton.IsEnabled=selected?.Archived==true&&!busy&&!pending&&!published;
        SendButton.IsEnabled=pending&&!busy&&!string.IsNullOrWhiteSpace(AuthorBox.Text)&&!string.IsNullOrWhiteSpace(EmailBox.Text);
        AuthorBox.IsEnabled=!busy;EmailBox.IsEnabled=!busy;LevelsList.IsEnabled=!busy;ShowArchivedBox.IsEnabled=!busy;
        CancelButton.Visibility=busy?Visibility.Visible:Visibility.Collapsed;Progress.IsIndeterminate=busy;
    }
    async Task Run(Func<CancellationToken,Task> operation)
    {
        if(busy)return;busy=true;cancellation=new();Refresh();
        try{await operation(cancellation.Token);}
        catch(OperationCanceledException){StatusText.Text="Операция остановлена. Подготовленный сеанс можно проверить или обновить.";}
        catch(Exception ex){StatusText.Text=ex.Message;MessageBox.Show(this,ex.Message,"Git · Paletica",MessageBoxButton.OK,MessageBoxImage.Warning);}
        finally{busy=false;cancellation.Dispose();cancellation=null;Refresh();if(closeAfter){closeAfter=false;_ = Dispatcher.BeginInvoke(Close);}}
    }
    async void Load_Click(object sender,RoutedEventArgs e)
    {
        if(session?.Prepared==true&&!published&&MessageBox.Show(this,"В этом сеансе есть неотправленные изменения. Новый сеанс загрузит main заново. Прежняя рабочая папка останется на диске. Продолжить?","Новый сеанс Git",MessageBoxButton.YesNo,MessageBoxImage.Question)!=MessageBoxResult.Yes)return;
        await Run(async token=>
        {
            StatusText.Text="Загружаем main в отдельную рабочую копию…";
            var next=new GitContentSession(RemoteBox.Text,Path.Combine(appData,"GitSessions"));await next.Load(token);session=next;published=false;
            if(AuthorBox.Text.Length==0)AuthorBox.Text=(await next.Config("user.name",token)).Trim();if(EmailBox.Text.Length==0)EmailBox.Text=(await next.Config("user.email",token)).Trim();
            if(export!=null)
            {
                var level=JsonNode.Parse(export.Manifest)!["levels"]![0]!;int number=Math.Max(next.NextNumber,level["number"]!.GetValue<int>());string id=level["id"]!.GetValue<string>();
                if(next.Levels.Any(l=>l.Id==id))id=id[..Math.Min(id.Length,80)]+"_"+number;
                GitNumberBox.Text=number.ToString();GitIdBox.Text=id;
            }
            DiffBox.Text="Изменения не подготовлены. Выберите действие слева.";WorkingFolderBox.Text=next.Folder;Filter();
            CatalogueInfo.Text=$"Активных: {next.Levels.Count(l=>!l.Archived)} · в архиве: {next.Levels.Count(l=>l.Archived)} · следующий номер: {next.NextNumber}";
            StatusText.Text=export==null?"Каталог загружен. Для добавления картины сначала подготовьте её в редакторе.":"Каталог загружен. Можно добавить текущую картину или подготовить архивирование.";SavePreferences();
        });
    }
    void Filter()
    {
        var selected=(LevelsList.SelectedItem as GitLevel)?.Id;LevelsList.ItemsSource=session?.Levels.Where(l=>ShowArchivedBox.IsChecked==true||!l.Archived).ToList();
        LevelsList.SelectedItem=session?.Levels.FirstOrDefault(l=>l.Id==selected&&(ShowArchivedBox.IsChecked==true||!l.Archived));
    }
    void Filter_Changed(object sender,RoutedEventArgs e){if(ready)Filter();}
    void Level_Changed(object sender,SelectionChangedEventArgs e)
    {
        if(!ready)return;Refresh();PreviewImage.Source=null;ColourSamples.ItemsSource=null;
        if(session==null||LevelsList.SelectedItem is not GitLevel level)return;
        try
        {
            var info=session.LevelData(level.Id);var bytes=session.Drawing(level);if(bytes.Length>32*1024*1024)throw new FormatException("Рисунок превышает 32 МиБ.");
            var drawing=JsonNode.Parse(bytes)!;var regions=JsonSerializer.Deserialize<List<NativeRegion>>(drawing["regions"]!.ToJsonString(),Storage.Json)!;
            var colours=(JsonArray)info["colors"]!;var shades=new List<Swatch>();
            for(int i=0;i<colours.Count;i++)
            {
                var c=colours[i]!;string hex=c["target"]!.GetValue<string>();shades.Add(new(){Id=c["id"]!.GetValue<string>(),Recipe=new(hex,[],[],"Git",0)});
                var ids=((JsonArray)c["regions"]!).Select(v=>v!.GetValue<string>()).ToHashSet();foreach(var r in regions.Where(r=>ids.Contains(r.Id)))r.Colour=i;
            }
            var viewBox=((JsonArray)drawing["viewBox"]!).Select(v=>v!.GetValue<double>()).ToArray();
            foreach(var r in regions){var geometry=Geometry.Parse(r.D);var transform=new TransformGroup();transform.Children.Add(new TranslateTransform(-viewBox[0],-viewBox[1]));transform.Children.Add(new ScaleTransform(1000/viewBox[2],1000/viewBox[3]));geometry.Transform=transform;geometry.Freeze();r.Geometry=geometry;}
            PreviewImage.Source=Storage.Render(new Draft{Palette=shades,Regions=regions},300);ColourSamples.ItemsSource=shades.Select(s=>s.Hex).ToArray();
        }
        catch(Exception ex){StatusText.Text="Не удалось показать превью: "+ex.Message;}
    }
    async void Add_Click(object sender,RoutedEventArgs e)
    {
        if(session==null||export==null)return;await Run(async token=>
        {
            if(!int.TryParse(GitNumberBox.Text,out int number)||number<1)throw new FormatException("Укажите положительный номер в Git.");
            string id=GitIdBox.Text.Trim();if(!System.Text.RegularExpressions.Regex.IsMatch(id,@"^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$")||System.Text.RegularExpressions.Regex.IsMatch(id,@"^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])$",System.Text.RegularExpressions.RegexOptions.IgnoreCase))throw new FormatException("Укажите допустимый новый ID: латиница, цифры, дефис, подчёркивание; до 96 символов.");
            var changed=JsonNode.Parse(export.Manifest)!;changed["levels"]![0]!["id"]=id;changed["levels"]![0]!["number"]=number;changed["levels"]![0]!["image"]!["url"]="images/"+id+".json";
            await session.PrepareExport(new(JsonSerializer.SerializeToUtf8Bytes(changed,Storage.Json),export.Drawing),token);Prepared();
        });
    }
    async void Archive_Click(object sender,RoutedEventArgs e)=>await Archive(true);
    async void Restore_Click(object sender,RoutedEventArgs e)=>await Archive(false);
    async Task Archive(bool archived)
    {
        if(session==null||LevelsList.SelectedItem is not GitLevel selected)return;
        await Run(async token=>{await session.PrepareArchive(selected.Id,archived,token);Prepared();});
    }
    void Prepared()
    {
        DiffBox.Text=session!.Diff;StatusText.Text="Подготовлено: "+session.Summary+". Проверьте diff, затем нажмите «Сделать commit и push».";Filter();
        CatalogueInfo.Text=$"Активных: {session.Levels.Count(l=>!l.Archived)} · в архиве: {session.Levels.Count(l=>l.Archived)} · следующий номер: {session.NextNumber}";
    }
    async void Send_Click(object sender,RoutedEventArgs e)
    {
        if(session==null)return;await Run(async token=>
        {
            StatusText.Text="Проверяем main, создаём commit и отправляем… При запросе входа используйте окно Git.";
            string sha=await session.Publish(AuthorBox.Text,EmailBox.Text,token);published=true;SavePreferences();StatusText.Text="Отправлено в main: "+sha+". Серверное автообновление подхватит изменения. Для следующего действия обновите сеанс.";
        });
    }
    void Identity_Changed(object sender,TextChangedEventArgs e){if(ready)Refresh();}
    void Cancel_Click(object sender,RoutedEventArgs e)=>cancellation?.Cancel();
}
