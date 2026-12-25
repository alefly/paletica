using System.Diagnostics;
using System.Security.Cryptography;
using System.Text.Json.Nodes;
using System.Text.RegularExpressions;
namespace PaleticaStudio.Core;

public sealed record GitLevel(string Id,int Number,bool Archived,int Colours,string ImagePath)
{
    public string Caption=>$"{Number}. {Id}";
    public string Detail=>$"{Colours} оттенков"+(Archived?" · в архиве":" · активный");
}
public sealed record GitExport(byte[] Manifest,byte[] Drawing);
public sealed class GitMainChangedException() : InvalidOperationException("Каталог обновился. Загружаем актуальную версию перед публикацией.");

// Each session owns a fresh clone. No user's checkout or unrelated changes are staged.
public sealed class GitContentSession
{
    readonly string remote;
    readonly Dictionary<string,string> preparedHashes=new(StringComparer.Ordinal);
    JsonObject manifest=null!;
    string baseCommit="",committed="";
    public string Folder { get; }
    public string Remote=>remote;
    public bool Prepared=>preparedHashes.Count>0;
    public string Summary { get; private set; }="";
    public string Diff { get; private set; }="";
    public string Commit=>committed;
    public int NextNumber=>Levels.Count==0?1:checked(Levels.Max(l=>l.Number)+1);
    public List<GitLevel> Levels { get; private set; }=[];

    public GitContentSession(string remote,string parent)
    {
        remote=remote.Trim();if(remote.Length is <1 or >2048||remote.Any(char.IsControl)||remote.StartsWith('-'))throw new FormatException("Укажите URL Git-репозитория.");
        if(Uri.TryCreate(remote,UriKind.Absolute,out var uri)&&uri.Scheme is "http" or "https"&&uri.UserInfo.Length>0)throw new FormatException("Не указывайте пароль или токен в URL. Используйте обычный вход через Git Credential Manager или SSH.");
        this.remote=remote;Folder=Path.GetFullPath(Path.Combine(parent,Guid.NewGuid().ToString("N")));
    }
    public async Task Load(CancellationToken token)
    {
        if(Directory.Exists(Folder))throw new IOException("Эта рабочая копия уже существует. Обновите сеанс.");
        Directory.CreateDirectory(Path.GetDirectoryName(Folder)!);
        await Run(null,["clone","--depth=1","--single-branch","--branch","main","--",remote,Folder],token);
        baseCommit=(await Git(["rev-parse","HEAD"],token)).Trim();manifest=ReadManifest();RefreshLevels();
    }
    JsonObject ReadManifest()
    {
        var path=Contained("resources/levels.json");if(new FileInfo(path).Length>32L*1024*1024)throw new FormatException("Каталог превышает 32 МиБ.");
        var root=JsonNode.Parse(File.ReadAllBytes(path)) as JsonObject??throw new FormatException("Неверный каталог.");
        if(root["schema"]?.GetValue<int>()!=1||root["levels"] is not JsonArray)throw new FormatException("Нужен resources/levels.json с schema=1.");return root;
    }
    void RefreshLevels()
    {
        var archivedValues=(manifest["archivedLevelIds"] as JsonArray)?.Select(n=>n!.GetValue<string>()).ToArray()??[];
        var archived=archivedValues.ToHashSet(StringComparer.Ordinal);if(archived.Count!=archivedValues.Length)throw new FormatException("Архив содержит повторные ID.");
        Levels=((JsonArray)manifest["levels"]!).Select(n=>new GitLevel(n!["id"]!.GetValue<string>(),n["number"]!.GetValue<int>(),archived.Contains(n["id"]!.GetValue<string>()),(n["colors"] as JsonArray)?.Count??0,n["image"]!["url"]!.GetValue<string>())).OrderBy(l=>l.Number).ToList();
        if(Levels.Select(l=>l.Id).Distinct().Count()!=Levels.Count||Levels.Select(l=>l.Number).Distinct().Count()!=Levels.Count||Levels.Any(l=>l.Number<1)||archived.Any(id=>Levels.All(l=>l.Id!=id)))throw new FormatException("Каталог содержит повторные номера/ID или неизвестный архивный ID.");
        foreach(var l in Levels)ImagePath(l.ImagePath);
    }
    static void ImagePath(string value)
    {
        if(!Regex.IsMatch(value,@"^images/[A-Za-z0-9][A-Za-z0-9._-]{0,120}\.json$"))throw new FormatException("Неверный путь рисунка в каталоге.");
    }
    string Contained(string relative)
    {
        var path=Path.GetFullPath(Path.Combine(Folder,relative.Replace('/',Path.DirectorySeparatorChar)));
        if(!path.StartsWith(Folder+Path.DirectorySeparatorChar,StringComparison.OrdinalIgnoreCase))throw new IOException("Путь вышел за рабочую копию.");
        for(string? current=path;current!=null&&!current.Equals(Folder,StringComparison.OrdinalIgnoreCase);current=Path.GetDirectoryName(current))
            if((File.Exists(current)||Directory.Exists(current))&&(File.GetAttributes(current)&FileAttributes.ReparsePoint)!=0)throw new IOException("Символические ссылки в каталоге ресурсов не поддерживаются.");
        return path;
    }
    public async Task PrepareExport(GitExport export,CancellationToken token)
    {
        EnsureIdle();var incoming=JsonNode.Parse(export.Manifest) as JsonObject??throw new FormatException("Неверный экспорт.");
        if(incoming["levels"] is not JsonArray {Count:1} list||incoming["schema"]?.GetValue<int>()!=1)throw new FormatException("Нужен экспорт ровно одного уровня.");
        var level=list[0]!.DeepClone();string id=level["id"]!.GetValue<string>();int number=level["number"]!.GetValue<int>();
        if(Levels.Any(l=>l.Id==id))throw new InvalidOperationException("Этот ID уже есть в Git. Для новой картинки укажите новый ID.");
        if(number<NextNumber)throw new InvalidOperationException($"В Git заняты прежние номера. Укажите номер не ниже {NextNumber} в редакторе.");
        string image=level["image"]!["url"]!.GetValue<string>();ImagePath(image);string path=Contained("resources/"+image);
        if(File.Exists(path))throw new IOException("Файл рисунка уже существует. Укажите другой ID.");
        string hash=Convert.ToHexString(SHA256.HashData(export.Drawing)).ToLowerInvariant();
        if(level["image"]!["sha256"]?.GetValue<string>()!=hash||level["image"]!["bytes"]?.GetValue<int>()!=export.Drawing.Length)throw new FormatException("Хеш или размер рисунка не совпадает с экспортом.");
        Directory.CreateDirectory(Path.GetDirectoryName(path)!);File.WriteAllBytes(path,export.Drawing);
        ((JsonArray)manifest["levels"]!).Add(level);Summary=$"Add Paletica level {number}: {id}";
        await FinishPreparation(["resources/levels.json","resources/"+image],token);
    }
    public async Task PrepareArchive(string id,bool archive,CancellationToken token)
    {
        EnsureIdle();var level=Levels.SingleOrDefault(l=>l.Id==id)??throw new InvalidOperationException("Уровень не найден.");
        if(level.Archived==archive)throw new InvalidOperationException(archive?"Уровень уже в архиве.":"Уровень уже активен.");
        var ids=(manifest["archivedLevelIds"] as JsonArray)?.Select(n=>n!.GetValue<string>()).ToHashSet(StringComparer.Ordinal)??[];
        if(archive)ids.Add(id);else ids.Remove(id);
        if(ids.Count>0)manifest["archivedLevelIds"]=new JsonArray(ids.Order(StringComparer.Ordinal).Select(v=>JsonValue.Create(v)).ToArray());else manifest.Remove("archivedLevelIds");
        Summary=$"{(archive?"Archive":"Restore")} Paletica level {level.Number}: {id}";
        await FinishPreparation(["resources/levels.json"],token);
    }
    public async Task PrepareReorder(string id,string otherId,int number,int otherNumber,CancellationToken token)
    {
        EnsureIdle();if(id==otherId)throw new InvalidOperationException("Выберите два разных уровня.");
        var first=((JsonArray)manifest["levels"]!).SingleOrDefault(n=>n!["id"]!.GetValue<string>()==id)??throw new InvalidOperationException("Уровень не найден.");
        var second=((JsonArray)manifest["levels"]!).SingleOrDefault(n=>n!["id"]!.GetValue<string>()==otherId)??throw new InvalidOperationException("Соседний уровень не найден.");
        if(first["number"]!.GetValue<int>()!=number||second["number"]!.GetValue<int>()!=otherNumber)throw new InvalidOperationException("Порядок уровней изменился. Обновите список и повторите перестановку.");
        first["number"]=otherNumber;second["number"]=number;
        Summary=$"Reorder Paletica levels: {id} to {otherNumber}, {otherId} to {number}";
        await FinishPreparation(["resources/levels.json"],token);
    }
    void EnsureIdle(){if(baseCommit.Length==0)throw new InvalidOperationException("Сначала загрузите Git-каталог.");if(Prepared)throw new InvalidOperationException("Сначала отправьте подготовленные изменения или обновите сеанс.");}
    async Task FinishPreparation(string[] files,CancellationToken token)
    {
        File.WriteAllText(Contained("resources/levels.json"),manifest.ToJsonString(Storage.Json)+"\n",new UTF8Encoding(false));
        foreach(string file in files)preparedHashes[file]=Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(Contained(file))));
        RefreshLevels();Diff=await Git(["diff","--no-ext-diff","--stat","--","resources"],token)+"\n"+await Git(["diff","--no-ext-diff","--","resources/levels.json"],token);
        if(files.Length>1)Diff+="\nНовый рисунок: "+files[1]+"\n";
        if(Diff.Length>80000)Diff=Diff[..80000]+"\n… Полный diff доступен в рабочей папке.";
    }
    public async Task<string> Publish(string author,string email,CancellationToken token)
    {
        if(!Prepared)throw new InvalidOperationException("Нет подготовленных изменений.");
        if(string.IsNullOrWhiteSpace(author)||string.IsNullOrWhiteSpace(email)||author.Any(char.IsControl)||email.Any(char.IsControl))throw new FormatException("Укажите имя и email автора коммита.");
        string remoteState=await Git(["ls-remote","origin","refs/heads/main"],token);string head=remoteState.Split((char[]?)null,StringSplitOptions.RemoveEmptyEntries).FirstOrDefault()??"";
        if(committed.Length>0&&head==committed)return committed;
        if(head!=baseCommit)throw new GitMainChangedException();
        if(committed.Length==0)
        {
            string local=(await Git(["rev-parse","HEAD"],token)).Trim();
            if(local!=baseCommit)
            {
                string parent=(await Git(["rev-parse","HEAD^"],token)).Trim();
                var paths=(await Git(["diff","--name-only",baseCommit,"HEAD","--"],token)).Split('\n',StringSplitOptions.RemoveEmptyEntries);
                if(parent!=baseCommit||paths.Any(p=>!preparedHashes.ContainsKey(p.TrimEnd('\r'))))throw new IOException("В рабочей копии обнаружен посторонний коммит. Обновите сеанс.");
                foreach(var (file,hash) in preparedHashes)if(Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(Contained(file))))!=hash)throw new IOException("Подготовленные файлы изменились вне редактора.");
                await Git(["diff","--exit-code","HEAD","--",..preparedHashes.Keys],token);committed=local;
            }
        }
        if(committed.Length==0)
        {
            foreach(var (file,hash) in preparedHashes)if(Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(Contained(file))))!=hash)throw new IOException("Подготовленные файлы изменились вне редактора. Обновите сеанс.");
            string status=await Git(["status","--porcelain=v1","-z","--untracked-files=all"],token);
            foreach(string entry in status.Split('\0',StringSplitOptions.RemoveEmptyEntries))if(entry.Length<4||!preparedHashes.ContainsKey(entry[3..]))throw new IOException("В рабочей копии есть посторонние изменения. Отправка остановлена.");
            await Git(["add","--",..preparedHashes.Keys],token);
            await Git(["-c","user.name="+author.Trim(),"-c","user.email="+email.Trim(),"commit","-m",Summary],token);
            committed=(await Git(["rev-parse","HEAD"],token)).Trim();
        }
        await Git(["push","origin","HEAD:refs/heads/main"],token);return committed;
    }
    public byte[] Drawing(GitLevel level)=>File.ReadAllBytes(Contained("resources/"+level.ImagePath));
    public JsonNode LevelData(string id)=>((JsonArray)manifest["levels"]!).Single(n=>n!["id"]!.GetValue<string>()==id)!.DeepClone();
    public async Task<bool> IsCurrent(CancellationToken token)
    {
        string remoteState=await Git(["ls-remote","origin","refs/heads/main"],token);
        return remoteState.Split((char[]?)null,StringSplitOptions.RemoveEmptyEntries).FirstOrDefault()==baseCommit;
    }
    public Task<string> Config(string key,CancellationToken token)=>Git(["config","--get",key],token,allowMissing:true);
    Task<string> Git(string[] args,CancellationToken token,bool allowMissing=false)=>Run(Folder,args,token,allowMissing);
    static async Task<string> Run(string? directory,string[] args,CancellationToken token,bool allowMissing=false)
    {
        var info=new ProcessStartInfo("git"){UseShellExecute=false,CreateNoWindow=true,RedirectStandardOutput=true,RedirectStandardError=true};
        if(directory!=null)info.WorkingDirectory=directory;foreach(string arg in args)info.ArgumentList.Add(arg);info.Environment["GIT_TERMINAL_PROMPT"]="0";
        using var process=new Process{StartInfo=info};using var timeout=CancellationTokenSource.CreateLinkedTokenSource(token);timeout.CancelAfter(TimeSpan.FromMinutes(4));
        try
        {
            process.Start();var output=process.StandardOutput.ReadToEndAsync();var error=process.StandardError.ReadToEndAsync();
            await process.WaitForExitAsync(timeout.Token);string stdout=await output,stderr=await error;
            if(process.ExitCode!=0&&!(allowMissing&&process.ExitCode==1))throw new IOException("Git: "+Redact(stderr.Length>0?stderr:stdout));return stdout;
        }
        catch(OperationCanceledException){try{process.Kill(entireProcessTree:true);}catch{}if(token.IsCancellationRequested)throw;throw new IOException("Операция Git превысила 4 минуты. Проверьте соединение и вход в Git.");}
        catch(System.ComponentModel.Win32Exception){throw new IOException("Git не найден. Установите Git for Windows и перезапустите редактор.");}
    }
    static string Redact(string text){text=Regex.Replace(text,@"(https?://)[^/@\s]+@","$1***@");return text.Length>12000?text[..12000]:text;}
}
