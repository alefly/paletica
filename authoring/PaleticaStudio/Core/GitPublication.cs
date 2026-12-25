using System.Security.Cryptography;
using System.Text.Json.Nodes;
namespace PaleticaStudio.Core;

public sealed class GitPreferences
{
    public string Remote { get; set; }="https://github.com/alefly/paletica.git";
    public string Author { get; set; }="";
    public string Email { get; set; }="";
    public static string AppFolder=>Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"PaleticaStudio");
    public static GitPreferences Load()
    {
        try{string path=Path.Combine(AppFolder,"git-settings.json");if(File.Exists(path)&&new FileInfo(path).Length<1024*1024)return JsonSerializer.Deserialize<GitPreferences>(File.ReadAllBytes(path),Storage.Json)??new();}catch{}
        return new();
    }
    public void Save(){Directory.CreateDirectory(AppFolder);File.WriteAllBytes(Path.Combine(AppFolder,"git-settings.json"),JsonSerializer.SerializeToUtf8Bytes(this,Storage.Json));}
}
public sealed record GitPublishResult(string Message,string Commit,bool AlreadyDone);

// One user action runs loading, validation, preparation, commit and push.
public sealed class GitPublication
{
    readonly GitPreferences preferences;
    readonly string parent;
    string pendingKey="";
    public GitContentSession? Session { get; private set; }
    public GitPublication(GitPreferences preferences,string? parent=null)
    {this.preferences=preferences;this.parent=parent??Path.Combine(GitPreferences.AppFolder,"GitSessions");}
    public async Task<GitContentSession> Load(CancellationToken token)
    {
        var next=new GitContentSession(preferences.Remote,parent);await next.Load(token);Session=next;pendingKey="";return next;
    }
    public Task<GitPublishResult> Publish(GitExport export,CancellationToken token,IProgress<(double,string)>? progress=null)
    {
        var root=JsonNode.Parse(export.Manifest)??throw new FormatException("Неверный экспорт.");
        if(root["schema"]?.GetValue<int>()!=1||root["levels"] is not JsonArray {Count:1} levels)throw new FormatException("Нужен один подготовленный уровень.");
        var incoming=levels[0]!;string id=incoming["id"]!.GetValue<string>();int number=incoming["number"]!.GetValue<int>();
        string key="publish:"+Convert.ToHexString(SHA256.HashData(export.Manifest))+":"+Convert.ToHexString(SHA256.HashData(export.Drawing));
        return Execute(key,async(s,ct)=>
        {
            var existing=s.Levels.SingleOrDefault(l=>l.Id==id);
            if(existing!=null)
            {
                var current=s.LevelData(id);
                if(existing.Number!=number||!JsonNode.DeepEquals(current["colors"],incoming["colors"])||!s.Drawing(existing).SequenceEqual(export.Drawing))throw new InvalidOperationException($"ID «{id}» уже опубликован с другими данными. Укажите новый ID и свободный номер в основном окне редактора.");
                if(!existing.Archived)return $"Уровень №{number} · {id} уже опубликован. Изменений нет.";
                await s.PrepareArchive(id,false,ct);return null;
            }
            if(number<s.NextNumber)throw new InvalidOperationException($"Номер {number} уже занят. Укажите свободный номер от {s.NextNumber} в основном окне редактора.");
            await s.PrepareExport(export,ct);return null;
        },$"Опубликован уровень №{number} · {id}.",token,progress);
    }
    public Task<GitPublishResult> Archive(string id,bool archive,CancellationToken token,IProgress<(double,string)>? progress=null)
    {
        return Execute((archive?"archive:":"restore:")+id,async(s,ct)=>
        {
            var level=s.Levels.SingleOrDefault(l=>l.Id==id)??throw new InvalidOperationException("Уровень больше не найден в каталоге.");
            if(level.Archived==archive)return archive?"Уровень уже в архиве.":"Уровень уже восстановлен.";
            await s.PrepareArchive(id,archive,ct);return null;
        },archive?"Уровень убран в архив.":"Уровень восстановлен.",token,progress);
    }
    public Task<GitPublishResult> Reorder(string id,string otherId,int number,int otherNumber,CancellationToken token,IProgress<(double,string)>? progress=null)
    {
        if(id==otherId||number==otherNumber)throw new InvalidOperationException("Для перестановки нужны два разных уровня.");
        return Execute($"reorder:{id}:{otherId}:{number}:{otherNumber}",async(s,ct)=>
        {
            var first=s.Levels.SingleOrDefault(l=>l.Id==id)??throw new InvalidOperationException("Уровень больше не найден в каталоге.");
            var second=s.Levels.SingleOrDefault(l=>l.Id==otherId)??throw new InvalidOperationException("Соседний уровень больше не найден в каталоге.");
            if(first.Number==otherNumber&&second.Number==number)return "Уровни уже стоят в указанном порядке.";
            await s.PrepareReorder(id,otherId,number,otherNumber,ct);return null;
        },$"Порядок сохранён: уровень {id} теперь №{otherNumber}.",token,progress);
    }
    async Task<GitPublishResult> Execute(string key,Func<GitContentSession,CancellationToken,Task<string?>> prepare,string success,CancellationToken token,IProgress<(double,string)>? progress)
    {
        for(int attempt=0;attempt<2;attempt++)
        {
            token.ThrowIfCancellationRequested();progress?.Report((.08,"Сверяем каталог…"));
            if(Session==null||(Session.Prepared&&pendingKey!=key)||(!Session.Prepared&&!await Session.IsCurrent(token)))await Load(token);
            var session=Session!;
            if(!session.Prepared)
            {
                progress?.Report((.5,"Готовим уровень…"));string? noChange=await prepare(session,token);
                if(noChange!=null){pendingKey="";progress?.Report((1,noChange));return new(noChange,"",true);}
                pendingKey=key;
            }
            progress?.Report((.3,"Используем сохранённые настройки Git…"));
            string author=preferences.Author?.Trim()??"",email=preferences.Email?.Trim()??"";
            if(author.Length==0)author=(await session.Config("user.name",token)).Trim();
            if(email.Length==0)email=(await session.Config("user.email",token)).Trim();
            if(author.Length==0||email.Length==0)throw new InvalidOperationException("В Git не настроены имя и email автора. Укажите их один раз в дополнительных настройках окна «Уровни».");
            try
            {
                progress?.Report((.72,"Публикуем…"));string sha=await session.Publish(author,email,token);pendingKey="";
                progress?.Report((1,success));return new(success,sha,false);
            }
            catch(GitMainChangedException)when(attempt==0)
            {progress?.Report((.12,"Каталог изменился. Обновляем и повторяем…"));Session=null;pendingKey="";}
            catch(GitMainChangedException){throw new InvalidOperationException("Каталог снова обновился. Нажмите кнопку публикации ещё раз.");}
        }
        throw new InvalidOperationException("Каталог сейчас часто обновляется. Нажмите кнопку ещё раз через несколько секунд.");
    }
}
